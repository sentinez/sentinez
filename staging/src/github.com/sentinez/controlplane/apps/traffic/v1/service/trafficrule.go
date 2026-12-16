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

package trafficsvc

import (
	"context"
	"strings"

	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szprotobuf"
	trafficpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/traffic/v1"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"google.golang.org/protobuf/proto"
)

// _paramLocation the param of REDIRECT and ROUTE_TO the edge goes to.
const _paramLocation = "location"

// _trafficRuleUpdatable the fields of a traffic rule an update writes.
var _trafficRuleUpdatable = []string{
	trafficpb.TrafficRule_Name, trafficpb.TrafficRule_Description,
	trafficpb.TrafficRule_Expr, trafficpb.TrafficRule_Status,
	trafficpb.TrafficRule_Priority, trafficpb.TrafficRule_Action,
	trafficpb.TrafficRule_ActionParams,
}

// CreateTrafficRule creates a traffic rule in the resource of its owner.
func (srv *TrafficService) CreateTrafficRule(ctx context.Context,
	req *trafficpb.CreateTrafficRuleRequest,
) (*trafficpb.CreateTrafficRuleResponse, error) {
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

	return &trafficpb.CreateTrafficRuleResponse{Id: created.GetId()}, nil
}

// GetTrafficRule retrieves a traffic rule by id.
func (srv *TrafficService) GetTrafficRule(ctx context.Context,
	req *trafficpb.GetTrafficRuleRequest,
) (*trafficpb.GetTrafficRuleResponse, error) {
	rule, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId(), authz.Read)
	if err != nil {
		return nil, err
	}

	return &trafficpb.GetTrafficRuleResponse{Trafficrule: rule}, nil
}

// UpdateTrafficRule updates the fields of a traffic rule its update_mask
// names; the rule they make must be valid.
func (srv *TrafficService) UpdateTrafficRule(ctx context.Context,
	req *trafficpb.UpdateTrafficRuleRequest,
) (*trafficpb.UpdateTrafficRuleResponse, error) {
	if req.GetTrafficrule() == nil {
		return nil, szerror.StatusInvalidArgumentF("trafficrule is required")
	}

	rule, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId(), authz.Write)
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(rule)
	paths, err := szprotobuf.ApplyMask(rule, req.GetTrafficrule(),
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

	return &trafficpb.UpdateTrafficRuleResponse{Trafficrule: rule}, nil
}

// DeleteTrafficRule removes a traffic rule by id.
func (srv *TrafficService) DeleteTrafficRule(ctx context.Context,
	req *trafficpb.DeleteTrafficRuleRequest,
) (*trafficpb.DeleteTrafficRuleResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.trafficRuleRepo.Get,
		"traffic rule", req.GetId(), authz.Write)
	if err != nil {
		return nil, err
	}

	if err = srv.trafficRuleRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &trafficpb.DeleteTrafficRuleResponse{}, nil
}

// ListTrafficRules lists the traffic rules of the resources of the
// caller.
func (srv *TrafficService) ListTrafficRules(ctx context.Context,
	req *trafficpb.ListTrafficRulesRequest,
) (*trafficpb.ListTrafficRulesResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &trafficpb.ListTrafficRulesResponse{}, err
	}

	rules, total, err := srv.trafficRuleRepo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &trafficpb.ListTrafficRulesResponse{
		Trafficrules: rules,
		Total:        total,
	}, nil
}

// validateTrafficRule rejects a rule the edge could not run: an
// expression outside of szrule.Schema, or a REDIRECT or ROUTE_TO without
// a location.
func validateTrafficRule(rule *trafficpb.TrafficRule) error {
	if rule == nil {
		return szerror.StatusInvalidArgumentF("trafficrule is required")
	}

	if err := szrule.ValidateExpression(rule.GetExpr()); err != nil {
		return szerror.StatusInvalidArgumentF("expr: %v", err)
	}

	return validateLocation(rule)
}

// validateLocation requires the location of a REDIRECT or ROUTE_TO, on
// one line: the edge writes it into a header.
func validateLocation(rule *trafficpb.TrafficRule) error {
	switch rule.GetAction() {
	case rulepb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT,
		rulepb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO:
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
