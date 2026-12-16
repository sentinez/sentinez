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

// Package deliveryhdl serves the delivery service over gRPC.
package deliveryhdl

import (
	"context"

	deliverysvc "github.com/sentinez/controlplane/apps/delivery/v1/service"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
)

var _ deliverypb.DeliveryServiceServer = (*Delivery)(nil)

// New creates a new Delivery handler.
func New(
	service *deliverysvc.DeliveryService,
) deliverypb.DeliveryServiceServer {
	return &Delivery{service: service}
}

// Delivery implements the DeliveryServiceServer interface.
type Delivery struct {
	service *deliverysvc.DeliveryService
}

func (h *Delivery) CreateTrafficRule(ctx context.Context,
	req *deliverypb.CreateTrafficRuleRequest,
) (*deliverypb.CreateTrafficRuleResponse, error) {
	return h.service.CreateTrafficRule(ctx, req)
}

func (h *Delivery) GetTrafficRule(ctx context.Context,
	req *deliverypb.GetTrafficRuleRequest,
) (*deliverypb.GetTrafficRuleResponse, error) {
	return h.service.GetTrafficRule(ctx, req)
}

func (h *Delivery) UpdateTrafficRule(ctx context.Context,
	req *deliverypb.UpdateTrafficRuleRequest,
) (*deliverypb.UpdateTrafficRuleResponse, error) {
	return h.service.UpdateTrafficRule(ctx, req)
}

func (h *Delivery) DeleteTrafficRule(ctx context.Context,
	req *deliverypb.DeleteTrafficRuleRequest,
) (*deliverypb.DeleteTrafficRuleResponse, error) {
	return h.service.DeleteTrafficRule(ctx, req)
}

func (h *Delivery) ListTrafficRules(ctx context.Context,
	req *deliverypb.ListTrafficRulesRequest,
) (*deliverypb.ListTrafficRulesResponse, error) {
	return h.service.ListTrafficRules(ctx, req)
}

func (h *Delivery) Status(ctx context.Context,
	req *deliverypb.StatusRequest,
) (*deliverypb.StatusResponse, error) {
	return h.service.Status(ctx, req)
}
