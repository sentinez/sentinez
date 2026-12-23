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

	"github.com/sentinez/controlplane/pkg/authz"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// ListRecaps implements pb.AnalyticServiceServer: the caller sees the
// recaps of its tenants.
func (hdl *AnalyticHandler) ListRecaps(ctx context.Context,
	req *pb.ListRecapsRequest) (*pb.ListRecapsResponse, error) {
	req, ok, err := authz.ScopedTenants(ctx, hdl.authz, req)
	if err != nil || !ok {
		return &pb.ListRecapsResponse{}, err
	}

	return hdl.service.ListRecaps(ctx, req)
}

// GetRecap implements pb.AnalyticServiceServer; the service checks the
// access to the recap.
func (hdl *AnalyticHandler) GetRecap(ctx context.Context,
	req *pb.GetRecapRequest) (*pb.GetRecapResponse, error) {
	return hdl.service.GetRecap(ctx, req)
}

// GetYearRecap implements pb.AnalyticServiceServer; the service checks the
// access to the tenant.
func (hdl *AnalyticHandler) GetYearRecap(ctx context.Context,
	req *pb.GetYearRecapRequest) (*pb.GetYearRecapResponse, error) {
	return hdl.service.GetYearRecap(ctx, req)
}

// GenerateRecaps implements pb.AnalyticServiceServer. Its x_method opens it
// to the services only.
func (hdl *AnalyticHandler) GenerateRecaps(ctx context.Context,
	req *pb.GenerateRecapsRequest) (*pb.GenerateRecapsResponse, error) {
	return hdl.service.GenerateRecaps(ctx, req)
}
