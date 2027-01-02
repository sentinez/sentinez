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
	"strings"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/rowsize"
	"github.com/sentinez/defense/szrule"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
)

// _paramLocation the param of REDIRECT and ROUTE_TO the edge goes to.
const _paramLocation = "location"

// _trafficRuleUpdatable the fields of a traffic rule an update writes.
var _trafficRuleUpdatable = []string{
	deliverypb.TrafficRule_Name, deliverypb.TrafficRule_Description,
	deliverypb.TrafficRule_Expr, deliverypb.TrafficRule_Status,
	deliverypb.TrafficRule_Priority, deliverypb.TrafficRule_Action,
	deliverypb.TrafficRule_ActionParams,
}

// CreateTrafficRule creates a traffic rule in the resource of its owner.
func (srv *DeliveryService) CreateTrafficRule(ctx context.Context,
	req *deliverypb.CreateTrafficRuleRequest,
) (*deliverypb.CreateTrafficRuleResponse, error) {
	rule := req.GetTrafficrule()
	if err := validateTrafficRule(rule); err != nil {
		return nil, err
	}

	owner, err := srv.authz.NewOwner(ctx, rule.GetOwner().GetResourceId())
	if err != nil {
		return nil, err
	}

	rule.Owner = owner

	created, err := srv.trafficRuleRepo.Create(ctx, rule)
	if err != nil {
		return nil, err
	}

	return &deliverypb.CreateTrafficRuleResponse{Id: created.GetId()}, nil
}

// GetTrafficRule retrieves a traffic rule by id.
func (srv *DeliveryService) GetTrafficRule(ctx context.Context,
	req *deliverypb.GetTrafficRuleRequest,
) (*deliverypb.GetTrafficRuleResponse, error) {
	rule, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId())
	if err != nil {
		return nil, err
	}

	return &deliverypb.GetTrafficRuleResponse{Trafficrule: rule}, nil
}

// UpdateTrafficRule updates the fields of a traffic rule its update_mask
// names; the rule they make must be valid.
func (srv *DeliveryService) UpdateTrafficRule(ctx context.Context,
	req *deliverypb.UpdateTrafficRuleRequest,
) (*deliverypb.UpdateTrafficRuleResponse, error) {
	if req.GetTrafficrule() == nil {
		return nil, szerror.StatusInvalidArgumentF("trafficrule is required")
	}

	rule, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(rule)
	paths, err := protobuf.ApplyMask(rule, req.GetTrafficrule(),
		req.GetUpdateMask(), _trafficRuleUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = validateTrafficRule(rule); err != nil {
		return nil, err
	}

	if err = srv.trafficRuleRepo.Update(ctx, rule, paths); err != nil {
		return nil, err
	}

	auditchange.Set(ctx, before, rule, paths)

	return &deliverypb.UpdateTrafficRuleResponse{Trafficrule: rule}, nil
}

// DeleteTrafficRule removes a traffic rule by id.
func (srv *DeliveryService) DeleteTrafficRule(ctx context.Context,
	req *deliverypb.DeleteTrafficRuleRequest,
) (*deliverypb.DeleteTrafficRuleResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId())
	if err != nil {
		return nil, err
	}

	if err = srv.trafficRuleRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &deliverypb.DeleteTrafficRuleResponse{}, nil
}

// ListTrafficRules lists the traffic rules of the resources of the
// caller.
func (srv *DeliveryService) ListTrafficRules(ctx context.Context,
	req *deliverypb.ListTrafficRulesRequest,
) (*deliverypb.ListTrafficRulesResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &deliverypb.ListTrafficRulesResponse{}, err
	}

	rules, total, err := srv.trafficRuleRepo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &deliverypb.ListTrafficRulesResponse{
		Trafficrules: rules,
		Total:        total,
	}, nil
}

// validateTrafficRule rejects a rule the edge could not run: an
// expression outside of szrule.Schema, or a REDIRECT or ROUTE_TO without
// a location.
func validateTrafficRule(rule *deliverypb.TrafficRule) error {
	if rule == nil {
		return szerror.StatusInvalidArgumentF("trafficrule is required")
	}

	if err := rowsize.CheckRule(rule, rule.GetActionParams()); err != nil {
		return err
	}

	if err := szrule.ValidateExpression(rule.GetExpr()); err != nil {
		return szerror.StatusInvalidArgumentF("expr: %v", err)
	}

	return validateLocation(rule)
}

// validateLocation requires the location of a REDIRECT or ROUTE_TO, on
// one line: the edge writes it into a header.
func validateLocation(rule *deliverypb.TrafficRule) error {
	switch rule.GetAction() {
	case secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT,
		secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO:
	default:
		return nil
	}

	field := rule.GetActionParams().GetFields()[_paramLocation]
	loc := field.GetStringValue()
	if loc == "" || strings.ContainsAny(loc, "\r\n") {
		return szerror.StatusInvalidArgumentF(
			"action_params.%s: a location on one line is required",
			_paramLocation)
	}

	return nil
}
