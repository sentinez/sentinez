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

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/rowsize"
	"github.com/sentinez/defense/szrule"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	"google.golang.org/protobuf/proto"
)

// _cdnRuleUpdatable the fields of a CDN rule an update writes.
var _cdnRuleUpdatable = []string{
	deliverypb.CDNRule_Name, deliverypb.CDNRule_Description,
	deliverypb.CDNRule_Expr, deliverypb.CDNRule_Status,
	deliverypb.CDNRule_Priority,
}

// CreateCDNRule creates a CDN rule in the resource of its owner.
func (srv *DeliveryService) CreateCDNRule(ctx context.Context,
	req *deliverypb.CreateCDNRuleRequest,
) (*deliverypb.CreateCDNRuleResponse, error) {
	rule := req.GetCdnrule()
	if err := validateCDNRule(rule); err != nil {
		return nil, err
	}

	owner, err := srv.authz.NewOwner(ctx, rule.GetOwner().GetResourceId())
	if err != nil {
		return nil, err
	}

	rule.Owner = owner

	created, err := srv.cdnRuleRepo.Create(ctx, rule)
	if err != nil {
		return nil, err
	}

	return &deliverypb.CreateCDNRuleResponse{Id: created.GetId()}, nil
}

// GetCDNRule retrieves a CDN rule by id.
func (srv *DeliveryService) GetCDNRule(ctx context.Context,
	req *deliverypb.GetCDNRuleRequest,
) (*deliverypb.GetCDNRuleResponse, error) {
	rule, err := authz.Owned(ctx, srv.authz, srv.cdnRuleRepo.Get,
		"CDN rule", req.GetId())
	if err != nil {
		return nil, err
	}

	return &deliverypb.GetCDNRuleResponse{Cdnrule: rule}, nil
}

// UpdateCDNRule updates the fields of a CDN rule its update_mask names;
// the rule they make must be valid.
func (srv *DeliveryService) UpdateCDNRule(ctx context.Context,
	req *deliverypb.UpdateCDNRuleRequest,
) (*deliverypb.UpdateCDNRuleResponse, error) {
	if req.GetCdnrule() == nil {
		return nil, szerror.StatusInvalidArgumentF("cdnrule is required")
	}

	rule, err := authz.Owned(ctx, srv.authz, srv.cdnRuleRepo.Get,
		"CDN rule", req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(rule)
	paths, err := protobuf.ApplyMask(rule, req.GetCdnrule(),
		req.GetUpdateMask(), _cdnRuleUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = validateCDNRule(rule); err != nil {
		return nil, err
	}

	if err = srv.cdnRuleRepo.Update(ctx, rule, paths); err != nil {
		return nil, err
	}

	auditchange.Set(ctx, before, rule, paths)

	return &deliverypb.UpdateCDNRuleResponse{Cdnrule: rule}, nil
}

// DeleteCDNRule removes a CDN rule by id.
func (srv *DeliveryService) DeleteCDNRule(ctx context.Context,
	req *deliverypb.DeleteCDNRuleRequest,
) (*deliverypb.DeleteCDNRuleResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.cdnRuleRepo.Get,
		"CDN rule", req.GetId())
	if err != nil {
		return nil, err
	}

	if err = srv.cdnRuleRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &deliverypb.DeleteCDNRuleResponse{}, nil
}

// ListCDNRules lists the CDN rules of the resources of the caller.
func (srv *DeliveryService) ListCDNRules(ctx context.Context,
	req *deliverypb.ListCDNRulesRequest,
) (*deliverypb.ListCDNRulesResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &deliverypb.ListCDNRulesResponse{}, err
	}

	rules, total, err := srv.cdnRuleRepo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	return &deliverypb.ListCDNRulesResponse{
		Cdnrules: rules,
		Total:    total,
	}, nil
}

// validateCDNRule rejects a rule the edge could not run: an expression
// outside of szrule.Schema.
func validateCDNRule(rule *deliverypb.CDNRule) error {
	if rule == nil {
		return szerror.StatusInvalidArgumentF("cdnrule is required")
	}

	if err := rowsize.Check(rule); err != nil {
		return err
	}

	if err := szrule.ValidateExpression(rule.GetExpr()); err != nil {
		return szerror.StatusInvalidArgumentF("expr: %v", err)
	}

	return nil
}
