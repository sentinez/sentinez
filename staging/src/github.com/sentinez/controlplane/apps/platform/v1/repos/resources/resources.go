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

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

func New(ctx context.Context, p dbx.Platform) (*Resources, error) {
	storage, err := sqlb.Open[platformpb.Resource](
		ctx,
		p,
		schema.PlatformResources(),
	)
	if err != nil {
		return nil, err
	}

	return &Resources{
		storage: storage,
	}, nil
}

var _ platformrepos.IResource = (*Resources)(nil)

type Resources struct {
	storage dbx.Database[platformpb.Resource]
}

// List implements IResource.
func (rsc *Resources) List(ctx context.Context,
	req *platformpb.ListResourceRequest,
) (*platformpb.ListResourceResponse, error) {

	q := rsc.listQ(req)

	resources, err := rsc.storage.CollectRows(ctx, q, platformpb.ScanResource)
	if err != nil {
		return nil, err
	}

	resp := &platformpb.ListResourceResponse{Resources: resources}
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
	rs *platformpb.Resource) error {
	_, err := rsc.storage.Insert(ctx,
		sqlb.UpsertBuilder(rsc.storage, resourceRow(rs)))

	return err
}

func (rsc *Resources) Create(
	ctx context.Context, rs *platformpb.Resource,
) (*platformpb.Resource, error) {

	rs.Id = szrand.NewUUID(prefix.TenantResource)

	return rsc.storage.CollectOneRow(ctx,
		sqlb.InsertReturning(rsc.storage, resourceRow(rs),
			platformpb.ResourceColumns()...),
		platformpb.ScanOneResource)
}

// resourceRow is the stored columns of rs.
func resourceRow(rs *platformpb.Resource) sqlb.M {
	return sqlb.M{
		platformpb.Resource_Id:        rs.GetId(),
		platformpb.Resource_TenantId:  rs.GetTenantId(),
		platformpb.Resource_Name:      rs.GetName(),
		platformpb.Resource_Domain:    rs.GetDomain(),
		platformpb.Resource_Locations: rs.GetLocations(),
		platformpb.Resource_Status:    rs.GetStatus(),
		platformpb.Resource_TlsMode:   rs.GetTlsMode(),
		platformpb.Resource_Namespace: rs.GetNamespace(),
	}
}

// Update writes the columns of the fields of rs paths names, as
// protobuf.ApplyMask returns them; a path of no column is skipped.
func (rsc *Resources) Update(ctx context.Context, rs *platformpb.Resource,
	paths []string) error {

	q := sqlb.UpdateBuilder(rsc.storage, rs.GetId()).
		SetMap(resourceRow(rs).Only(paths))

	_, err := rsc.storage.Exec(ctx, q)

	return err
}

func (rsc *Resources) Get(
	ctx context.Context, id string) (*platformpb.Resource, error) {
	q := rsc.selectQ(nil).Where(sqlb.Eq{platformpb.Resource_Id: id})

	return rsc.storage.CollectOneRow(ctx, q, platformpb.ScanOneResource)
}

func (rsc *Resources) Delete(ctx context.Context, id string) error {
	return rsc.storage.Delete(ctx, id)
}

// listQ selects the page of resources matching the filters of req.
func (rsc *Resources) listQ(
	req *platformpb.ListResourceRequest,
) sqlb.SelectStmt {
	q := rsc.selectQ(req.GetPage())
	if req.GetStatus() != typepb.Status_STATUS_UNSPECIFIED {
		q = q.Where(sqlb.Eq{platformpb.Resource_Status: req.GetStatus()})
	}

	if len(req.GetResourceDomain()) != 0 {
		q = q.Where(
			sqlb.Eq{platformpb.Resource_Domain: req.GetResourceDomain()})
	}

	if len(req.GetResourceNamespace()) != 0 {
		q = q.Where(sqlb.Eq{
			platformpb.Resource_Namespace: req.GetResourceNamespace()})
	}

	if len(req.GetResourceName()) != 0 {
		q = q.Where(sqlb.Eq{platformpb.Resource_Name: req.GetResourceName()})
	}

	if len(req.GetTenantIds()) != 0 {
		q = q.Where(sqlb.Eq{platformpb.Resource_TenantId: req.GetTenantIds()})
	}

	return q
}

func (rsc *Resources) selectQ(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(rsc.storage, page,
		platformpb.ResourceColumns()...)
}
