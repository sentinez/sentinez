// Copyright 2025 Sentinéz Labs.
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

package resourcerepo

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	consolerepos "github.com/sentinez/controlplane/apps/console/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

func New(ctx context.Context, appConf *settingpb.Config) (*Resources, error) {
	storage, err := postgres.New[consolepb.Resource](ctx, appConf,
		schema.ConsoleResources())
	if err != nil {
		return nil, err
	}

	return &Resources{
		storage: storage,
	}, nil
}

var _ consolerepos.IResource = (*Resources)(nil)

type Resources struct {
	storage dbx.Database[consolepb.Resource]
}

// List implements IResource.
func (rsc *Resources) List(ctx context.Context,
	req *consolepb.ListResourceRequest,
) (*consolepb.ListResourceResponse, error) {

	q := rsc.listQ(req)

	resources, err := rsc.storage.CollectRows(ctx, q, consolepb.ScanResource)
	if err != nil {
		return nil, err
	}

	resp := &consolepb.ListResourceResponse{Resources: resources}
	if req.GetPage().GetTotal() {
		resp.Total, err = rsc.storage.Total(ctx)
		if err != nil {
			return nil, err
		}
	}

	return resp, nil
}

// Upsert inserts rs under its own id, or replaces the stored row when the
// id exists.
func (rsc *Resources) Upsert(ctx context.Context,
	rs *consolepb.Resource) error {
	row, err := resourceRow(rs)
	if err != nil {
		return err
	}

	_, err = rsc.storage.Insert(ctx, postgres.UpsertBuilder(rsc.storage, row))

	return err
}

func (rsc *Resources) Create(
	ctx context.Context, rs *consolepb.Resource) (*consolepb.Resource, error) {

	rs.Id = szrand.NewUUID(szprefix.TenantResource)

	row, err := resourceRow(rs)
	if err != nil {
		return nil, err
	}

	return rsc.storage.CollectOneRow(ctx,
		postgres.InsertReturning(rsc.storage, row,
			consolepb.ResourceColumns()...),
		consolepb.ScanOneResource)
}

// resourceRow is the stored columns of rs.
func resourceRow(rs *consolepb.Resource) (postgres.M, error) {
	traffic, err := postgres.ProtoJSON(rs.GetTrafficControl())
	if err != nil {
		return nil, fmt.Errorf("traffic control: %w", err)
	}

	return postgres.M{
		consolepb.Resource_Id:        rs.GetId(),
		consolepb.Resource_TenantId:  rs.GetTenantId(),
		consolepb.Resource_Name:      rs.GetName(),
		consolepb.Resource_Domain:    rs.GetDomain(),
		consolepb.Resource_Locations: rs.GetLocations(),
		consolepb.Resource_Status:    rs.GetStatus(),
		consolepb.Resource_TlsMode:   rs.GetTlsMode(),
		consolepb.Resource_Namespace: rs.GetNamespace(),

		consolepb.Resource_TrafficControl: traffic,
	}, nil
}

// Update writes the columns of the fields of rs paths names, as
// szprotobuf.ApplyMask returns them; a path of no column is skipped.
func (rsc *Resources) Update(ctx context.Context, rs *consolepb.Resource,
	paths []string) error {

	row, err := resourceRow(rs)
	if err != nil {
		return err
	}

	q := postgres.UpdateBuilder(rsc.storage, rs.GetId()).
		SetMap(row.Only(paths))

	_, err = rsc.storage.Exec(ctx, q)

	return err
}

func (rsc *Resources) Get(
	ctx context.Context, id string) (*consolepb.Resource, error) {
	q := rsc.selectQ(nil).Where(sq.Eq{consolepb.Resource_Id: id})

	return rsc.storage.CollectOneRow(ctx, q, consolepb.ScanOneResource)
}

func (rsc *Resources) Delete(ctx context.Context, id string) error {
	return rsc.storage.Delete(ctx, id)
}

// listQ selects the page of resources matching the filters of req.
func (rsc *Resources) listQ(
	req *consolepb.ListResourceRequest,
) sq.SelectBuilder {
	q := rsc.selectQ(req.GetPage())
	if req.GetStatus() != typepb.Status_STATUS_UNSPECIFIED {
		q = q.Where(sq.Eq{consolepb.Resource_Status: req.GetStatus()})
	}

	if len(req.GetResourceDomain()) != 0 {
		q = q.Where(
			sq.Eq{consolepb.Resource_Domain: req.GetResourceDomain()})
	}

	if len(req.GetResourceNamespace()) != 0 {
		q = q.Where(sq.Eq{
			consolepb.Resource_Namespace: req.GetResourceNamespace()})
	}

	if len(req.GetResourceName()) != 0 {
		q = q.Where(sq.Eq{consolepb.Resource_Name: req.GetResourceName()})
	}

	if len(req.GetTenantIds()) != 0 {
		q = q.Where(sq.Eq{consolepb.Resource_TenantId: req.GetTenantIds()})
	}

	return q
}

func (rsc *Resources) selectQ(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(rsc.storage, page,
		consolepb.ResourceColumns()...)
}
