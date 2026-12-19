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

	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/pkg/szcodec/szprotobuf"
	"github.com/sentinez/pkg/szerror"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"google.golang.org/protobuf/proto"
)

// _dashboard names a dashboard in the errors.
const _dashboard = "dashboard"

// _dashboardUpdatable the fields of a dashboard an update writes.
var _dashboardUpdatable = []string{
	pb.Dashboard_Name, pb.Dashboard_Description, pb.Dashboard_Layout,
}

// CreateDashboard implements pb.AnalyticServiceServer.
func (srv *AnalyticService) CreateDashboard(ctx context.Context,
	req *pb.CreateDashboardRequest) (*pb.CreateDashboardResponse, error) {
	dashboard := &pb.Dashboard{
		Name:        req.GetName(),
		Description: req.GetDescription(),
		Layout:      req.GetLayout(),
	}
	if err := srv.checkDashboard(dashboard); err != nil {
		return nil, err
	}

	owner, err := srv.authz.NewOwner(ctx, req.GetResourceId())
	if err != nil {
		return nil, err
	}
	dashboard.Owner = owner

	created, err := srv.dashboards.Create(ctx, dashboard)
	if err != nil {
		return nil, err
	}

	return &pb.CreateDashboardResponse{Id: created.GetId()}, nil
}

// GetDashboard implements pb.AnalyticServiceServer.
func (srv *AnalyticService) GetDashboard(ctx context.Context,
	req *pb.GetDashboardRequest) (*pb.GetDashboardResponse, error) {
	dashboard, err := authz.Owned(ctx, srv.authz, srv.dashboards.Get,
		_dashboard, req.GetId(), authz.Read)
	if err != nil {
		return nil, err
	}

	return &pb.GetDashboardResponse{Dashboard: dashboard}, nil
}

// UpdateDashboard updates the fields of a dashboard its update_mask names;
// the dashboard they make must be valid.
func (srv *AnalyticService) UpdateDashboard(ctx context.Context,
	req *pb.UpdateDashboardRequest) (*pb.UpdateDashboardResponse, error) {
	dashboard, err := authz.Owned(ctx, srv.authz, srv.dashboards.Get,
		_dashboard, req.GetId(), authz.Write)
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(dashboard)
	paths, err := szprotobuf.ApplyMask(dashboard, &pb.Dashboard{
		Name:        req.GetName(),
		Description: req.GetDescription(),
		Layout:      req.GetLayout(),
	}, req.GetUpdateMask(), _dashboardUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = srv.checkDashboard(dashboard); err != nil {
		return nil, err
	}

	if err = srv.dashboards.Update(ctx, dashboard, paths); err != nil {
		return nil, err
	}

	auditchange.Set(ctx, before, dashboard, paths)

	return &pb.UpdateDashboardResponse{Dashboard: dashboard}, nil
}

// DeleteDashboard implements pb.AnalyticServiceServer.
func (srv *AnalyticService) DeleteDashboard(ctx context.Context,
	req *pb.DeleteDashboardRequest) (*pb.DeleteDashboardResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.dashboards.Get,
		_dashboard, req.GetId(), authz.Write)
	if err != nil {
		return nil, err
	}

	if err = srv.dashboards.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &pb.DeleteDashboardResponse{}, nil
}

// ListDashboards implements pb.AnalyticServiceServer.
func (srv *AnalyticService) ListDashboards(ctx context.Context,
	req *pb.ListDashboardsRequest) (*pb.ListDashboardsResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &pb.ListDashboardsResponse{}, err
	}

	dashboards, total, err := srv.dashboards.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &pb.ListDashboardsResponse{
		Dashboards: dashboards,
		Total:      total,
	}, nil
}

// checkDashboard fails, an invalid argument, unless the dashboard has a
// name and its panels, of distinct ids, can be drawn.
func (srv *AnalyticService) checkDashboard(dashboard *pb.Dashboard) error {
	if dashboard.GetName() == "" {
		return szerror.StatusInvalidArgumentF("name is required")
	}

	seen := make(map[string]struct{}, len(dashboard.GetLayout().GetPanels()))
	for _, panel := range dashboard.GetLayout().GetPanels() {
		if _, ok := seen[panel.GetId()]; ok {
			return szerror.StatusInvalidArgumentF(
				"panel %s: duplicate id", panel.GetId())
		}
		seen[panel.GetId()] = struct{}{}

		if err := srv.checkPanel(panel); err != nil {
			return err
		}
	}

	return nil
}

// checkPanel fails unless the query of panel is one its type draws.
func (srv *AnalyticService) checkPanel(panel *pb.ChartPanel) error {
	query := panel.GetQuery()
	if panel.GetType() == pb.ChartType_CHART_TYPE_STAT &&
		query.GetGroupBy() != "" {
		return szerror.StatusInvalidArgumentF(
			"panel %s: a stat has no group", panel.GetId())
	}

	return srv.checkChart(query)
}
