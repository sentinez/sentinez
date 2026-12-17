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

func (h *Delivery) CreateCDNRule(ctx context.Context,
	req *deliverypb.CreateCDNRuleRequest,
) (*deliverypb.CreateCDNRuleResponse, error) {
	return h.service.CreateCDNRule(ctx, req)
}

func (h *Delivery) GetCDNRule(ctx context.Context,
	req *deliverypb.GetCDNRuleRequest,
) (*deliverypb.GetCDNRuleResponse, error) {
	return h.service.GetCDNRule(ctx, req)
}

func (h *Delivery) UpdateCDNRule(ctx context.Context,
	req *deliverypb.UpdateCDNRuleRequest,
) (*deliverypb.UpdateCDNRuleResponse, error) {
	return h.service.UpdateCDNRule(ctx, req)
}

func (h *Delivery) DeleteCDNRule(ctx context.Context,
	req *deliverypb.DeleteCDNRuleRequest,
) (*deliverypb.DeleteCDNRuleResponse, error) {
	return h.service.DeleteCDNRule(ctx, req)
}

func (h *Delivery) ListCDNRules(ctx context.Context,
	req *deliverypb.ListCDNRulesRequest,
) (*deliverypb.ListCDNRulesResponse, error) {
	return h.service.ListCDNRules(ctx, req)
}

func (h *Delivery) CreateWaitingRoomRule(ctx context.Context,
	req *deliverypb.CreateWaitingRoomRuleRequest,
) (*deliverypb.CreateWaitingRoomRuleResponse, error) {
	return h.service.CreateWaitingRoomRule(ctx, req)
}

func (h *Delivery) GetWaitingRoomRule(ctx context.Context,
	req *deliverypb.GetWaitingRoomRuleRequest,
) (*deliverypb.GetWaitingRoomRuleResponse, error) {
	return h.service.GetWaitingRoomRule(ctx, req)
}

func (h *Delivery) UpdateWaitingRoomRule(ctx context.Context,
	req *deliverypb.UpdateWaitingRoomRuleRequest,
) (*deliverypb.UpdateWaitingRoomRuleResponse, error) {
	return h.service.UpdateWaitingRoomRule(ctx, req)
}

func (h *Delivery) DeleteWaitingRoomRule(ctx context.Context,
	req *deliverypb.DeleteWaitingRoomRuleRequest,
) (*deliverypb.DeleteWaitingRoomRuleResponse, error) {
	return h.service.DeleteWaitingRoomRule(ctx, req)
}

func (h *Delivery) ListWaitingRoomRules(ctx context.Context,
	req *deliverypb.ListWaitingRoomRulesRequest,
) (*deliverypb.ListWaitingRoomRulesResponse, error) {
	return h.service.ListWaitingRoomRules(ctx, req)
}

func (h *Delivery) Status(ctx context.Context,
	req *deliverypb.StatusRequest,
) (*deliverypb.StatusResponse, error) {
	return h.service.Status(ctx, req)
}
