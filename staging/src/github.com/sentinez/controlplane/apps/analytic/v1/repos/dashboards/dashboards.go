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

// Package dashboardsrepo stores the dashboards of the resources.
package dashboardsrepo

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szdef/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// The layout column holds the proto JSON of the layout: fields by their
// proto name, enums by their value name.
var _marshalLayout = protojson.MarshalOptions{UseProtoNames: true}

var _ analyticrepos.IDashboard = (*Dashboards)(nil)

// Dashboards the Postgres repository of the dashboards.
type Dashboards struct {
	storage dbx.Database[analyticpb.Dashboard]
}

// New returns the repository of the sztable.AnalyticDashboards table.
func New(ctx context.Context,
	appConf *settingpb.Config) (analyticrepos.IDashboard, error) {
	storage, err := postgres.New[analyticpb.Dashboard](ctx, appConf,
		schema.AnalyticDashboards())
	if err != nil {
		return nil, err
	}

	return &Dashboards{storage: storage}, nil
}

// Create implements IDashboard.
func (r *Dashboards) Create(ctx context.Context,
	model *analyticpb.Dashboard) (*analyticpb.Dashboard, error) {
	model.Id = szrand.NewUUID(szprefix.Dashboard)

	row, err := rowOf(model)
	if err != nil {
		return nil, err
	}

	return r.storage.CollectOneRow(ctx,
		postgres.InsertReturning(r.storage, row,
			analyticpb.DashboardColumns()...),
		analyticpb.ScanOneDashboard)
}

// Update implements IDashboard.
func (r *Dashboards) Update(ctx context.Context,
	model *analyticpb.Dashboard, paths []string) error {
	row, err := rowOf(model)
	if err != nil {
		return err
	}

	_, err = r.storage.Exec(ctx,
		postgres.UpdateBuilder(r.storage, model.GetId()).
			SetMap(row.Only(paths)))

	return err
}

// Get implements IDashboard.
func (r *Dashboards) Get(ctx context.Context,
	id string) (*analyticpb.Dashboard, error) {
	builder := r.selectQuery(nil).Where(sq.Eq{analyticpb.Dashboard_Id: id})

	return r.storage.Select(ctx, builder, analyticpb.ScanOneDashboard)
}

// Delete implements IDashboard.
func (r *Dashboards) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// List implements IDashboard.
func (r *Dashboards) List(ctx context.Context,
	req *analyticpb.ListDashboardsRequest,
) ([]*analyticpb.Dashboard, int64, error) {
	builder := filtered(r.selectQuery(req.GetPage()), req)

	models, err := r.storage.CollectRows(ctx, builder,
		analyticpb.ScanDashboard)
	if err != nil || !req.GetPage().GetTotal() {
		return models, 0, err
	}

	var total int64
	err = r.storage.Query(ctx,
		filtered(postgres.CountBuilder(r.storage), req), &total)
	if err != nil {
		return nil, 0, err
	}

	return models, total, nil
}

// filtered builder with the conditions of req.
func filtered(builder sq.SelectBuilder,
	req *analyticpb.ListDashboardsRequest) sq.SelectBuilder {
	if ids := req.GetIds(); len(ids) > 0 {
		builder = builder.Where(sq.Eq{analyticpb.Dashboard_Id: ids})
	}
	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sq.Eq{analyticpb.Dashboard_OwnerResourceId: ids})
	}

	return builder
}

// rowOf the stored columns of model.
func rowOf(model *analyticpb.Dashboard) (postgres.M, error) {
	layout := model.GetLayout()
	if layout == nil {
		layout = &analyticpb.DashboardLayout{}
	}

	data, err := _marshalLayout.Marshal(layout)
	if err != nil {
		return nil, err
	}

	owner := model.GetOwner()

	return postgres.M{
		analyticpb.Dashboard_Id:              model.GetId(),
		analyticpb.Dashboard_Name:            model.GetName(),
		analyticpb.Dashboard_Description:     model.GetDescription(),
		analyticpb.Dashboard_Layout:          string(data),
		analyticpb.Dashboard_OwnerResourceId: owner.GetResourceId(),
		analyticpb.Dashboard_OwnerTenantId:   owner.GetTenantId(),
	}, nil
}

func (r *Dashboards) selectQuery(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(r.storage, page,
		analyticpb.DashboardColumns()...)
}
