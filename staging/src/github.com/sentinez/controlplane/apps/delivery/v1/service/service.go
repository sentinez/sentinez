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

// Package deliverysvc implements the delivery service: the traffic, CDN
// and waiting room rules of the Delivery of the resources.
package deliverysvc

import (
	"context"

	deliveryrepos "github.com/sentinez/controlplane/apps/delivery/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
)

var _ deliverypb.DeliveryServiceServer = (*DeliveryService)(nil)

// Repos the repositories of the delivery rules.
type Repos struct {
	TrafficRule     deliveryrepos.ITrafficRule
	CDNRule         deliveryrepos.ICDNRule
	WaitingRoomRule deliveryrepos.IWaitingRoomRule
}

// New creates a new DeliveryService.
func New(repos Repos, az *authz.Authorizer) *DeliveryService {
	return &DeliveryService{
		trafficRuleRepo: repos.TrafficRule,
		cdnRuleRepo:     repos.CDNRule,
		roomRuleRepo:    repos.WaitingRoomRule,
		authz:           az,
	}
}

// DeliveryService handles the traffic, CDN and waiting room rules.
type DeliveryService struct {
	trafficRuleRepo deliveryrepos.ITrafficRule
	cdnRuleRepo     deliveryrepos.ICDNRule
	roomRuleRepo    deliveryrepos.IWaitingRoomRule
	authz           *authz.Authorizer
}

// Status returns the health status of the service.
func (srv *DeliveryService) Status(_ context.Context,
	_ *deliverypb.StatusRequest,
) (*deliverypb.StatusResponse, error) {
	return &deliverypb.StatusResponse{Msg: "OK"}, nil
}
