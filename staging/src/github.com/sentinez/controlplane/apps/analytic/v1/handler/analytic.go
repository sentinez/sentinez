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

	"github.com/sentinez/common/szlog"
	analyticsvc "github.com/sentinez/controlplane/apps/analytic/v1/service"
	"github.com/sentinez/controlplane/pkg/authz"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

var _ pb.AnalyticServiceServer = (*AnalyticHandler)(nil)

type AnalyticHandler struct {
	service *analyticsvc.AnalyticService
	authz   *authz.Authorizer
}

// New returns the handler of service. The caller sees the events and the
// activities of the resources az gives it.
func New(
	service *analyticsvc.AnalyticService,
	az *authz.Authorizer,
) pb.AnalyticServiceServer {
	return &AnalyticHandler{
		service: service,
		authz:   az,
	}
}

func (hdl *AnalyticHandler) Status(ctx context.Context,
	req *pb.StatusRequest) (*pb.StatusResponse, error) {

	szlog.Debugf("[AnalyticHandler.Status] req = %v", req)

	resp, err := hdl.service.Status(ctx, req)
	if err != nil {
		szlog.Errorf("[AnalyticHandler.Status] failed: %v", err)
		return nil, err
	}

	return resp, nil
}

func (hdl *AnalyticHandler) ListActivities(ctx context.Context,
	req *pb.ListActivitiesRequest) (*pb.ListActivitiesResponse, error) {

	szlog.Debugf("[AnalyticHandler.ListActivities] req = %v", req)

	req, ok, err := authz.Scoped(ctx, hdl.authz, req)
	if err != nil || !ok {
		return &pb.ListActivitiesResponse{}, err
	}

	resp, err := hdl.service.ListActivities(ctx, req)
	if err != nil {
		szlog.Errorf("[AnalyticHandler.ListActivities] error: %v", err)
		return nil, err
	}

	return resp, nil
}
