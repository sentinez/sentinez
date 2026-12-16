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

// Package trafficsvc implements the traffic service: the traffic rules
// of the TrafficControl of the resources.
package trafficsvc

import (
	"context"

	trafficrepos "github.com/sentinez/controlplane/apps/traffic/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	trafficpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/traffic/v1"
)

var _ trafficpb.TrafficServiceServer = (*TrafficService)(nil)

// New creates a new TrafficService.
func New(
	trafficRuleRepo trafficrepos.ITrafficRule,
	az *authz.Authorizer,
) *TrafficService {
	return &TrafficService{
		trafficRuleRepo: trafficRuleRepo,
		authz:           az,
	}
}

// TrafficService handles the traffic rules.
type TrafficService struct {
	trafficRuleRepo trafficrepos.ITrafficRule
	authz           *authz.Authorizer
}

// Status returns the health status of the service.
func (srv *TrafficService) Status(_ context.Context,
	_ *trafficpb.StatusRequest,
) (*trafficpb.StatusResponse, error) {
	return &trafficpb.StatusResponse{Msg: "OK"}, nil
}
