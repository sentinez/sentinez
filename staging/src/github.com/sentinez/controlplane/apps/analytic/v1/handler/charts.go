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

package analytichdl

import (
	"context"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/authz"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// ListChartSources implements pb.AnalyticServiceServer.
func (hdl *AnalyticHandler) ListChartSources(ctx context.Context,
	req *pb.ListChartSourcesRequest) (*pb.ListChartSourcesResponse, error) {
	return hdl.service.ListChartSources(ctx, req)
}

// QueryChart implements pb.AnalyticServiceServer: the caller charts the
// events of its resources.
func (hdl *AnalyticHandler) QueryChart(ctx context.Context,
	req *pb.QueryChartRequest) (*pb.QueryChartResponse, error) {
	// a member of tnt_sentinez is not scoped: without a resource it would
	// read every event
	if len(req.GetResourceIds()) == 0 {
		return nil, szerror.StatusInvalidArgumentF("resource_ids is required")
	}

	req, ok, err := authz.Scoped(ctx, hdl.authz, req)
	if err != nil || !ok {
		return &pb.QueryChartResponse{}, err
	}

	return hdl.service.QueryChart(ctx, req)
}

// CreateDashboard implements pb.AnalyticServiceServer; the service checks
// the access to the dashboards.
func (hdl *AnalyticHandler) CreateDashboard(ctx context.Context,
	req *pb.CreateDashboardRequest) (*pb.CreateDashboardResponse, error) {
	return hdl.service.CreateDashboard(ctx, req)
}

// GetDashboard implements pb.AnalyticServiceServer.
func (hdl *AnalyticHandler) GetDashboard(ctx context.Context,
	req *pb.GetDashboardRequest) (*pb.GetDashboardResponse, error) {
	return hdl.service.GetDashboard(ctx, req)
}

// UpdateDashboard implements pb.AnalyticServiceServer.
func (hdl *AnalyticHandler) UpdateDashboard(ctx context.Context,
	req *pb.UpdateDashboardRequest) (*pb.UpdateDashboardResponse, error) {
	return hdl.service.UpdateDashboard(ctx, req)
}

// DeleteDashboard implements pb.AnalyticServiceServer.
func (hdl *AnalyticHandler) DeleteDashboard(ctx context.Context,
	req *pb.DeleteDashboardRequest) (*pb.DeleteDashboardResponse, error) {
	return hdl.service.DeleteDashboard(ctx, req)
}

// ListDashboards implements pb.AnalyticServiceServer.
func (hdl *AnalyticHandler) ListDashboards(ctx context.Context,
	req *pb.ListDashboardsRequest) (*pb.ListDashboardsResponse, error) {
	return hdl.service.ListDashboards(ctx, req)
}
