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

// Package traffichdl serves the traffic service over gRPC.
package traffichdl

import (
	"context"

	trafficsvc "github.com/sentinez/controlplane/apps/traffic/v1/service"
	trafficpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/traffic/v1"
)

var _ trafficpb.TrafficServiceServer = (*Traffic)(nil)

// New creates a new Traffic handler.
func New(service *trafficsvc.TrafficService) trafficpb.TrafficServiceServer {
	return &Traffic{service: service}
}

// Traffic implements the TrafficServiceServer interface.
type Traffic struct {
	service *trafficsvc.TrafficService
}

func (h *Traffic) CreateTrafficRule(ctx context.Context,
	req *trafficpb.CreateTrafficRuleRequest,
) (*trafficpb.CreateTrafficRuleResponse, error) {
	return h.service.CreateTrafficRule(ctx, req)
}

func (h *Traffic) GetTrafficRule(ctx context.Context,
	req *trafficpb.GetTrafficRuleRequest,
) (*trafficpb.GetTrafficRuleResponse, error) {
	return h.service.GetTrafficRule(ctx, req)
}

func (h *Traffic) UpdateTrafficRule(ctx context.Context,
	req *trafficpb.UpdateTrafficRuleRequest,
) (*trafficpb.UpdateTrafficRuleResponse, error) {
	return h.service.UpdateTrafficRule(ctx, req)
}

func (h *Traffic) DeleteTrafficRule(ctx context.Context,
	req *trafficpb.DeleteTrafficRuleRequest,
) (*trafficpb.DeleteTrafficRuleResponse, error) {
	return h.service.DeleteTrafficRule(ctx, req)
}

func (h *Traffic) ListTrafficRules(ctx context.Context,
	req *trafficpb.ListTrafficRulesRequest,
) (*trafficpb.ListTrafficRulesResponse, error) {
	return h.service.ListTrafficRules(ctx, req)
}

func (h *Traffic) Status(ctx context.Context,
	req *trafficpb.StatusRequest,
) (*trafficpb.StatusResponse, error) {
	return h.service.Status(ctx, req)
}
