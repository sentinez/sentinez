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

package deliverysvc

import (
	"context"
	"fmt"

	"github.com/sentinez/controlplane/pkg/byname"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// ImportDelivery stores the traffic, CDN and waiting room rules of the
// Delivery of a proxy.yaml under owner.
func (srv *DeliveryService) ImportDelivery(ctx context.Context,
	owner *typepb.Owner, delivery *edgepb.Delivery) error {
	err := srv.importTrafficRules(ctx, owner, delivery.GetTrafficRules())
	if err != nil {
		return fmt.Errorf("traffic rules: %w", err)
	}

	if err = srv.importCDNRules(ctx, owner, delivery.GetCdn()); err != nil {
		return fmt.Errorf("cdn rules: %w", err)
	}

	err = srv.importRoomRules(ctx, owner, delivery.GetWaitingRooms())
	if err != nil {
		return fmt.Errorf("waiting rooms: %w", err)
	}

	return nil
}

// importTrafficRules stores the traffic rules of the Delivery of a
// proxy.yaml under owner, matched by name against the rules owner already
// has. Stored rules missing from rules are left untouched.
func (srv *DeliveryService) importTrafficRules(ctx context.Context,
	owner *typepb.Owner, rules []*deliveryrulepb.TrafficRule) error {
	if len(rules) == 0 {
		return nil
	}

	models := make([]*deliverypb.TrafficRule, 0, len(rules))
	for _, rule := range rules {
		model := trafficRuleFromEdge(owner, rule)
		if err := validateTrafficRule(model); err != nil {
			return fmt.Errorf("%q: %w", model.GetName(), err)
		}

		models = append(models, model)
	}

	stored, _, err := srv.trafficRuleRepo.List(ctx,
		&deliverypb.ListTrafficRulesRequest{
			ResourceIds: []string{owner.GetResourceId()},
		})
	if err != nil {
		return err
	}

	return byname.Upsert(ctx, stored, models, srv.upsertTrafficRule)
}

// upsertTrafficRule creates model, or updates the stored rule id when
// there is one.
func (srv *DeliveryService) upsertTrafficRule(ctx context.Context,
	model *deliverypb.TrafficRule, id string) error {
	if id == "" {
		_, err := srv.trafficRuleRepo.Create(ctx, model)
		return err
	}

	model.Id = id
	return srv.trafficRuleRepo.Update(ctx, model, _trafficRuleUpdatable)
}

// trafficRuleFromEdge maps a proxy.yaml traffic rule to the API model.
func trafficRuleFromEdge(owner *typepb.Owner,
	rule *deliveryrulepb.TrafficRule) *deliverypb.TrafficRule {
	return &deliverypb.TrafficRule{
		Owner:        owner,
		Name:         rule.GetName(),
		Description:  rule.GetDescription(),
		Expr:         rule.GetExpr(),
		Action:       rule.GetAction().GetType(),
		ActionParams: rule.GetAction().GetParams(),
		Status:       rule.GetStatus(),
		Priority:     rule.GetPriority(),
	}
}

// importCDNRules stores the CDN rules of the Delivery of a proxy.yaml
// under owner, matched by name against the rules owner already has.
// Stored rules missing from cdn are left untouched.
func (srv *DeliveryService) importCDNRules(ctx context.Context,
	owner *typepb.Owner, cdn []*deliveryrulepb.CDN) error {
	if len(cdn) == 0 {
		return nil
	}

	models := make([]*deliverypb.CDNRule, 0, len(cdn))
	for _, c := range cdn {
		model := cdnRuleFromEdge(owner, c.GetRule())
		if err := validateCDNRule(model); err != nil {
			return fmt.Errorf("%q: %w", model.GetName(), err)
		}

		models = append(models, model)
	}

	stored, _, err := srv.cdnRuleRepo.List(ctx,
		&deliverypb.ListCDNRulesRequest{
			ResourceIds: []string{owner.GetResourceId()},
		})
	if err != nil {
		return err
	}

	return byname.Upsert(ctx, stored, models, srv.upsertCDNRule)
}

// upsertCDNRule creates model, or updates the stored rule id when there
// is one.
func (srv *DeliveryService) upsertCDNRule(ctx context.Context,
	model *deliverypb.CDNRule, id string) error {
	if id == "" {
		_, err := srv.cdnRuleRepo.Create(ctx, model)
		return err
	}

	model.Id = id
	return srv.cdnRuleRepo.Update(ctx, model, _cdnRuleUpdatable)
}

// cdnRuleFromEdge maps a proxy.yaml CDN rule to the API model.
func cdnRuleFromEdge(owner *typepb.Owner,
	rule *deliveryrulepb.CDNRule) *deliverypb.CDNRule {
	return &deliverypb.CDNRule{
		Owner:       owner,
		Name:        rule.GetName(),
		Description: rule.GetDescription(),
		Expr:        rule.GetExpr(),
		Status:      rule.GetStatus(),
		Priority:    rule.GetPriority(),
	}
}

// importRoomRules stores the waiting rooms of the Delivery of a proxy.yaml
// under owner, matched by name against the rules owner already has.
// Stored rules missing from rooms are left untouched.
func (srv *DeliveryService) importRoomRules(ctx context.Context,
	owner *typepb.Owner, rooms []*deliveryrulepb.WaitingRoomRule) error {
	if len(rooms) == 0 {
		return nil
	}

	models := make([]*deliverypb.WaitingRoomRule, 0, len(rooms))
	for _, room := range rooms {
		model := roomRuleFromEdge(owner, room)
		if err := validateRoomRule(model); err != nil {
			return fmt.Errorf("%q: %w", model.GetName(), err)
		}

		models = append(models, model)
	}

	stored, _, err := srv.roomRuleRepo.List(ctx,
		&deliverypb.ListWaitingRoomRulesRequest{
			ResourceIds: []string{owner.GetResourceId()},
		})
	if err != nil {
		return err
	}

	return byname.Upsert(ctx, stored, models, srv.upsertRoomRule)
}

// upsertRoomRule creates model, or updates the stored rule id when there
// is one.
func (srv *DeliveryService) upsertRoomRule(ctx context.Context,
	model *deliverypb.WaitingRoomRule, id string) error {
	if id == "" {
		_, err := srv.roomRuleRepo.Create(ctx, model)
		return err
	}

	model.Id = id
	return srv.roomRuleRepo.Update(ctx, model, _roomRuleUpdatable)
}

// roomRuleFromEdge maps a proxy.yaml waiting room to the API model.
func roomRuleFromEdge(owner *typepb.Owner,
	room *deliveryrulepb.WaitingRoomRule) *deliverypb.WaitingRoomRule {
	return &deliverypb.WaitingRoomRule{
		Owner:           owner,
		Name:            room.GetName(),
		Description:     room.GetDescription(),
		Expr:            room.GetExpr(),
		Status:          room.GetStatus(),
		Priority:        room.GetPriority(),
		MaxConcurrent:   room.GetMaxConcurrent(),
		SessionDuration: room.GetSessionDuration(),
		RefreshInterval: room.GetRefreshInterval(),
		Message:         room.GetMessage(),
	}
}
