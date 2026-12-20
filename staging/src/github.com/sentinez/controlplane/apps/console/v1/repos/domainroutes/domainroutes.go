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

// Package domainrouterepo stores the routes of the domains in sqlb.
package domainrouterepo

import (
	"context"
	"encoding/json"

	consolerepos "github.com/sentinez/controlplane/apps/console/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/sqlb"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
)

var _ consolerepos.IDomainRoute = (*DomainRoutes)(nil)

// DomainRoutes the postgres IDomainRoute.
type DomainRoutes struct {
	storage dbx.Database[consolepb.DomainRoute]
}

// New returns the IDomainRoute of the platform p.
func New(ctx context.Context,
	p dbx.Platform) (consolerepos.IDomainRoute, error) {

	storage, err := sqlb.Open[consolepb.DomainRoute](
		ctx,
		p,
		schema.ConsoleDomainRoutes(),
	)
	if err != nil {
		return nil, err
	}

	return &DomainRoutes{storage: storage}, nil
}

// Upsert implements IDomainRoute.
func (r *DomainRoutes) Upsert(ctx context.Context,
	route *consolepb.DomainRoute) error {

	owner := route.GetOwner()
	_, err := r.storage.Insert(ctx, sqlb.UpsertBuilder(r.storage,
		sqlb.M{
			consolepb.DomainRoute_Id:              route.GetId(),
			consolepb.DomainRoute_Policy:          route.GetPolicy(),
			consolepb.DomainRoute_Targets:         route.GetTargets(),
			consolepb.DomainRoute_OwnerResourceId: owner.GetResourceId(),
			consolepb.DomainRoute_OwnerTenantId:   owner.GetTenantId(),
		}))

	return err
}

// Delete implements IDomainRoute.
func (r *DomainRoutes) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// List implements IDomainRoute.
func (r *DomainRoutes) List(ctx context.Context,
	resourceIds []string) ([]*consolepb.DomainRoute, error) {

	q := sqlb.SelectBuilder(r.storage, nil,
		consolepb.DomainRouteColumns()...)
	if len(resourceIds) != 0 {
		q = q.Where(
			sqlb.Eq{consolepb.DomainRoute_OwnerResourceId: resourceIds})
	}

	return r.storage.CollectRows(ctx, q, consolepb.ScanDomainRoute)
}

// CountTargeting implements IDomainRoute. The targets are stored as the
// JSON of their Go struct, so with their snake_case keys.
func (r *DomainRoutes) CountTargeting(ctx context.Context,
	clusterId string) (int64, error) {

	target, err := json.Marshal([]map[string]string{
		{"cluster_id": clusterId},
	})
	if err != nil {
		return 0, err
	}

	q := sqlb.CountBuilder(r.storage).Where(sqlb.JSONContains(
		r.storage.Dialect(), consolepb.DomainRoute_Targets, string(target)))

	var total int64
	err = r.storage.Query(ctx, q, &total)

	return total, err
}
