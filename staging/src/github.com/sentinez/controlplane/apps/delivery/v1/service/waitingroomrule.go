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
	"errors"
	"fmt"
	"time"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/rowsize"
	"github.com/sentinez/defense/szrule"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/proto"
)

// _roomRuleUpdatable the fields of a waiting room rule an update writes.
var _roomRuleUpdatable = []string{
	deliverypb.WaitingRoomRule_Name, deliverypb.WaitingRoomRule_Description,
	deliverypb.WaitingRoomRule_Expr, deliverypb.WaitingRoomRule_Status,
	deliverypb.WaitingRoomRule_Priority,
	deliverypb.WaitingRoomRule_MaxConcurrent,
	deliverypb.WaitingRoomRule_SessionDuration,
	deliverypb.WaitingRoomRule_RefreshInterval,
	deliverypb.WaitingRoomRule_Message,
}

// CreateWaitingRoomRule creates a waiting room rule in the resource of
// its owner.
func (srv *DeliveryService) CreateWaitingRoomRule(ctx context.Context,
	req *deliverypb.CreateWaitingRoomRuleRequest,
) (*deliverypb.CreateWaitingRoomRuleResponse, error) {
	rule := req.GetWaitingroomrule()
	if err := validateRoomRule(rule); err != nil {
		return nil, err
	}

	owner, err := srv.authz.NewOwner(ctx, rule.GetOwner().GetResourceId())
	if err != nil {
		return nil, err
	}

	rule.Owner = owner

	created, err := srv.roomRuleRepo.Create(ctx, rule)
	if err != nil {
		return nil, err
	}

	return &deliverypb.CreateWaitingRoomRuleResponse{Id: created.GetId()}, nil
}

// GetWaitingRoomRule retrieves a waiting room rule by id.
func (srv *DeliveryService) GetWaitingRoomRule(ctx context.Context,
	req *deliverypb.GetWaitingRoomRuleRequest,
) (*deliverypb.GetWaitingRoomRuleResponse, error) {
	rule, err := authz.Owned(ctx, srv.authz, srv.roomRuleRepo.Get,
		"waiting room rule", req.GetId())
	if err != nil {
		return nil, err
	}

	return &deliverypb.GetWaitingRoomRuleResponse{Waitingroomrule: rule}, nil
}

// UpdateWaitingRoomRule updates the fields of a waiting room rule its
// update_mask names; the rule they make must be valid.
func (srv *DeliveryService) UpdateWaitingRoomRule(ctx context.Context,
	req *deliverypb.UpdateWaitingRoomRuleRequest,
) (*deliverypb.UpdateWaitingRoomRuleResponse, error) {
	if req.GetWaitingroomrule() == nil {
		return nil, szerror.StatusInvalidArgumentF(
			"waitingroomrule is required")
	}

	rule, err := authz.Owned(ctx, srv.authz, srv.roomRuleRepo.Get,
		"waiting room rule", req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(rule)
	paths, err := protobuf.ApplyMask(rule, req.GetWaitingroomrule(),
		req.GetUpdateMask(), _roomRuleUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = validateRoomRule(rule); err != nil {
		return nil, err
	}

	if err = srv.roomRuleRepo.Update(ctx, rule, paths); err != nil {
		return nil, err
	}

	auditchange.Set(ctx, before, rule, paths)

	return &deliverypb.UpdateWaitingRoomRuleResponse{Waitingroomrule: rule}, nil
}

// DeleteWaitingRoomRule removes a waiting room rule by id.
func (srv *DeliveryService) DeleteWaitingRoomRule(ctx context.Context,
	req *deliverypb.DeleteWaitingRoomRuleRequest,
) (*deliverypb.DeleteWaitingRoomRuleResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.roomRuleRepo.Get,
		"waiting room rule", req.GetId())
	if err != nil {
		return nil, err
	}

	if err = srv.roomRuleRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &deliverypb.DeleteWaitingRoomRuleResponse{}, nil
}

// ListWaitingRoomRules lists the waiting room rules of the resources of
// the caller.
func (srv *DeliveryService) ListWaitingRoomRules(ctx context.Context,
	req *deliverypb.ListWaitingRoomRulesRequest,
) (*deliverypb.ListWaitingRoomRulesResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &deliverypb.ListWaitingRoomRulesResponse{}, err
	}

	rules, total, err := srv.roomRuleRepo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &deliverypb.ListWaitingRoomRulesResponse{
		Waitingroomrules: rules,
		Total:            total,
	}, nil
}

// validateRoomRule rejects a rule the edge could not run: an expression
// outside of szrule.Schema, a duration that is not positive, or an active
// room that admits no one.
func validateRoomRule(rule *deliverypb.WaitingRoomRule) error {
	if rule == nil {
		return szerror.StatusInvalidArgumentF("waitingroomrule is required")
	}

	if err := rowsize.Check(rule); err != nil {
		return err
	}

	if err := szrule.ValidateExpression(rule.GetExpr()); err != nil {
		return szerror.StatusInvalidArgumentF("expr: %v", err)
	}

	if rule.GetStatus() == typepb.Status_STATUS_ACTIVE &&
		rule.GetMaxConcurrent() < 1 {
		return szerror.StatusInvalidArgumentF(
			"max_concurrent must be at least 1")
	}

	err := errors.Join(
		roomDuration("session_duration", rule.GetSessionDuration()),
		roomDuration("refresh_interval", rule.GetRefreshInterval()))
	if err != nil {
		return szerror.StatusInvalidArgumentF("%v", err)
	}

	return nil
}

// roomDuration rejects value, the duration name of a room, unless it is
// empty (the default) or positive.
func roomDuration(name, value string) error {
	if value == "" {
		return nil
	}

	d, err := time.ParseDuration(value)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if d <= 0 {
		return fmt.Errorf("%s: must be positive", name)
	}

	return nil
}
