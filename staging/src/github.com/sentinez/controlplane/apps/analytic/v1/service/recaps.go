// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package analyticsvc

import (
	"context"
	"fmt"
	"slices"
	"time"

	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/retention"
	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szlog"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// _recapDelay how long after the end of a month its recap is made: the
	// late events are stored by then.
	_recapDelay = 2 * time.Hour
	// _recapTenants the tenants of a page of GenerateRecaps.
	_recapTenants = 20
	// _recapTimeout how long a query of a recap waits for its turn and is
	// computed: it reads a whole month, and no user waits for it.
	_recapTimeout = 2 * time.Minute
)

// TenantLister lists the tenants to recap; platformrepos.ITenant is one.
type TenantLister interface {
	List(ctx context.Context, req *platformpb.ListTenantRequest,
	) (*platformpb.ListTenantResponse, error)
}

// ResourceLister lists the resources of a tenant; platformrepos.IResource
// is one.
type ResourceLister interface {
	List(ctx context.Context, req *platformpb.ListResourceRequest,
	) (*platformpb.ListResourceResponse, error)
}

// Recaps what the monthly recaps of the tenants are made with.
type Recaps struct {
	repo      analyticrepos.IRecap
	tenants   TenantLister
	resources ResourceLister
	// turns those of the queries of the recaps, apart: they would hold back
	// the charts of the users.
	turns *turns
	now   func() time.Time
}

// NewRecaps stores in repo the monthly recaps of tenants, made of the events
// of their resources.
func NewRecaps(repo analyticrepos.IRecap, tenants TenantLister,
	resources ResourceLister) *Recaps {
	return &Recaps{
		repo:      repo,
		tenants:   tenants,
		resources: resources,
		turns:     newTurns(1, _recapTimeout),
		now:       time.Now,
	}
}

// ListRecaps implements pb.AnalyticServiceServer; the handler scopes req.
func (srv *AnalyticService) ListRecaps(ctx context.Context,
	req *pb.ListRecapsRequest) (*pb.ListRecapsResponse, error) {
	recaps, total, err := srv.recaps.repo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &pb.ListRecapsResponse{Recaps: recaps, Total: total}, nil
}

// GetRecap implements pb.AnalyticServiceServer.
func (srv *AnalyticService) GetRecap(ctx context.Context,
	req *pb.GetRecapRequest) (*pb.GetRecapResponse, error) {
	recap, err := srv.recaps.repo.Get(ctx, req.GetId())
	if err == nil {
		err = srv.authz.RequireTenant(ctx, recap.GetTenantId(), authz.Read)
	}
	if szerror.IsNotFound(err) || status.Code(err) == codes.NotFound {
		// the same whether it does not exist or is of another tenant
		return nil, szerror.StatusNotFoundF(
			"recap not found: id=%s", req.GetId())
	}
	if err != nil {
		return nil, err
	}

	previous, err := srv.recaps.repo.GetByPeriod(ctx, recap.GetTenantId(),
		recap.GetPeriodStart().AsTime().AddDate(0, -1, 0))
	if err != nil && !szerror.IsNotFound(err) {
		return nil, err
	}

	return &pb.GetRecapResponse{Recap: recap, Previous: previous}, nil
}

// GenerateRecaps implements pb.AnalyticServiceServer: it stores the recaps
// of the last month missing among a page of tenants. A tenant whose events
// can not be read is logged and left to the next call.
func (srv *AnalyticService) GenerateRecaps(ctx context.Context,
	req *pb.GenerateRecapsRequest) (*pb.GenerateRecapsResponse, error) {
	m, ok := recapMonth(srv.recaps.now())
	if !ok {
		return &pb.GenerateRecapsResponse{}, nil
	}

	listed, err := srv.recaps.tenants.List(ctx,
		&platformpb.ListTenantRequest{Page: &typepb.Pages{
			Index: req.GetPage(), Size: _recapTenants}})
	if err != nil {
		return nil, fmt.Errorf("tenant.List: %w", err)
	}

	missing, err := srv.recaps.missing(ctx, listed.GetTenants(), m)
	if err != nil {
		return nil, err
	}

	resp := &pb.GenerateRecapsResponse{
		More: len(listed.GetTenants()) == _recapTenants}
	for _, tenant := range missing {
		recap, err := srv.generateRecap(ctx, tenant, m)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			szlog.Errorf("recap: tenant %s: %v", tenant.id, err)
			continue
		}
		if recap != nil {
			resp.Recaps = append(resp.Recaps, recap)
		}
	}

	return resp, nil
}

// recapTenant a tenant to recap, and its resources: at least one.
type recapTenant struct {
	id          string
	resourceIds []string
}

// missing those of tenants to recap over m: they have no recap of it yet,
// have a resource, and were not created since. The calls after the one making
// the recaps are most of them, and end here.
func (r *Recaps) missing(ctx context.Context,
	tenants []*platformpb.Tenant, m month) ([]recapTenant, error) {
	var ids []string
	for _, tenant := range tenants {
		created := tenant.GetMetadata().GetCreatedAt()
		if created == nil || created.AsTime().Before(m.end) {
			ids = append(ids, tenant.GetId())
		}
	}

	recapped, err := r.repo.Recapped(ctx, ids, m.start)
	if err != nil {
		return nil, fmt.Errorf("recap.Recapped: %w", err)
	}

	ids = slices.DeleteFunc(ids, func(id string) bool {
		return slices.Contains(recapped, id)
	})
	if len(ids) == 0 {
		// no id would list the resources of every tenant
		return nil, nil
	}

	return r.withResources(ctx, ids)
}

// withResources the tenants of ids having a resource, in the order of ids.
func (r *Recaps) withResources(ctx context.Context,
	ids []string) ([]recapTenant, error) {
	resp, err := r.resources.List(ctx,
		&platformpb.ListResourceRequest{TenantIds: ids})
	if err != nil {
		return nil, fmt.Errorf("resource.List: %w", err)
	}

	byTenant := make(map[string][]string, len(ids))
	for _, resource := range resp.GetResources() {
		id := resource.GetTenantId()
		byTenant[id] = append(byTenant[id], resource.GetId())
	}

	var tenants []recapTenant
	for _, id := range ids {
		if owned := byTenant[id]; len(owned) > 0 {
			tenants = append(tenants,
				recapTenant{id: id, resourceIds: owned})
		}
	}

	return tenants, nil
}

// generateRecap stores the recap of tenant over m; none, without error, when
// another replica just did.
func (srv *AnalyticService) generateRecap(ctx context.Context,
	tenant recapTenant, m month) (*pb.Recap, error) {
	summary, err := srv.recapSummary(ctx, tenant.resourceIds, m)
	if err != nil {
		return nil, err
	}

	recap, err := srv.recaps.repo.Create(ctx, &pb.Recap{
		TenantId:    tenant.id,
		PeriodStart: timestamppb.New(m.start),
		PeriodEnd:   timestamppb.New(m.end),
		Summary:     summary,
	})
	if szerror.IsAlreadyExists(err) {
		// that replica tells of it
		return nil, nil
	}

	return recap, err
}

// month a calendar month (UTC): from start inclusive, to end exclusive.
type month struct {
	start, end time.Time
}

// recapMonth the month before the one of now; false while its last events
// may still come (_recapDelay), and once its first ones may be gone: a recap
// is of a whole month.
func recapMonth(now time.Time) (month, bool) {
	now = now.UTC()
	end := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	m := month{start: end.AddDate(0, -1, 0), end: end}

	ready := !now.Before(end.Add(_recapDelay))
	kept := !m.start.Before(now.Add(-retention.Events))

	return m, ready && kept
}
