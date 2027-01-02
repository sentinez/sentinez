// Copyright 2025 Duc-Hung Ho.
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

package securitysvc

import (
	"context"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szerror"
	securityrepos "github.com/sentinez/controlplane/apps/security/v1/repos"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/rowsize"
	"github.com/sentinez/defense/szrule"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/protobuf/proto"
)

var _ securitypb.SecurityServiceServer = (*SecurityService)(nil)

// New creates a new SecurityService.
func New(
	config *settingpb.Config,
	secRuleRepo securityrepos.ISecRule,
	secRateLimitRepo securityrepos.ISecRateLimit,
	secRulesetRepo securityrepos.ISecRuleset,
	botRepo securityrepos.IBot,
	az *authz.Authorizer,
) *SecurityService {
	return &SecurityService{
		config:           config,
		secRuleRepo:      secRuleRepo,
		secRateLimitRepo: secRateLimitRepo,
		secRulesetRepo:   secRulesetRepo,
		botRepo:          botRepo,
		authz:            az,
	}
}

// SecurityService handles security operations.
type SecurityService struct {
	config           *settingpb.Config
	secRuleRepo      securityrepos.ISecRule
	secRateLimitRepo securityrepos.ISecRateLimit
	secRulesetRepo   securityrepos.ISecRuleset
	botRepo          securityrepos.IBot
	authz            *authz.Authorizer
}

// mapSecRule converts a DB SecRule into an API SecRule response.
func (srv *SecurityService) mapSecRule(_ context.Context,
	dbRB *securitypb.SecRule,
) *securitypb.SecRule {
	if dbRB == nil {
		return nil
	}

	return &securitypb.SecRule{
		Id:           dbRB.GetId(),
		Name:         dbRB.GetName(),
		Description:  dbRB.GetDescription(),
		Expr:         dbRB.GetExpr(),
		Action:       dbRB.GetAction(),
		ActionParams: dbRB.GetActionParams(),
		Status:       dbRB.GetStatus(),
		Priority:     dbRB.GetPriority(),
		Owner:        dbRB.GetOwner(),
	}
}

// ── SecRule ────────────────────────────────────────────────────────────

// CreateSecRule creates a new WAF rule based
func (srv *SecurityService) CreateSecRule(ctx context.Context,
	req *securitypb.CreateSecRuleRequest,
) (*securitypb.CreateSecRuleResponse, error) {
	if err := validateSecRule(req.GetSecrule()); err != nil {
		return nil, err
	}

	owner, err := srv.authz.NewOwner(ctx,
		req.GetSecrule().GetOwner().GetResourceId())
	if err != nil {
		return nil, err
	}

	req.GetSecrule().Owner = owner

	created, err := srv.secRuleRepo.Create(ctx, req.GetSecrule())
	if err != nil {
		return nil, err
	}

	return &securitypb.CreateSecRuleResponse{Id: created.GetId()}, nil
}

func (srv *SecurityService) GetSecRule(ctx context.Context,
	req *securitypb.GetSecRuleRequest,
) (*securitypb.GetSecRuleResponse, error) {
	dbRB, err := authz.Owned(ctx, srv.authz, srv.secRuleRepo.Get,
		"sec rule", req.GetId())
	if err != nil {
		return nil, err
	}

	return &securitypb.
		GetSecRuleResponse{Secrule: srv.mapSecRule(ctx, dbRB)}, nil
}

// _secRuleUpdatable the fields of a sec rule an update writes.
var _secRuleUpdatable = []string{
	securitypb.SecRule_Name, securitypb.SecRule_Description,
	securitypb.SecRule_Expr, securitypb.SecRule_Status,
	securitypb.SecRule_Priority, securitypb.SecRule_Action,
	securitypb.SecRule_ActionParams,
}

// UpdateSecRule updates the fields of a WAF rule its update_mask names;
// the rule they make must be valid.
func (srv *SecurityService) UpdateSecRule(ctx context.Context,
	req *securitypb.UpdateSecRuleRequest,
) (*securitypb.UpdateSecRuleResponse, error) {
	if req.GetSecrule() == nil {
		return nil, szerror.StatusInvalidArgumentF("secrule is required")
	}

	dbRB, err := authz.Owned(ctx, srv.authz, srv.secRuleRepo.Get,
		"sec rule", req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(dbRB)
	paths, err := protobuf.ApplyMask(dbRB, req.GetSecrule(),
		req.GetUpdateMask(), _secRuleUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = validateSecRule(dbRB); err != nil {
		return nil, err
	}

	if err = srv.secRuleRepo.Update(ctx, dbRB, paths); err != nil {
		return nil, err
	}

	auditchange.Set(ctx, before, dbRB, paths)

	return &securitypb.
		UpdateSecRuleResponse{Secrule: srv.mapSecRule(ctx, dbRB)}, nil
}

func (srv *SecurityService) DeleteSecRule(ctx context.Context,
	req *securitypb.DeleteSecRuleRequest,
) (*securitypb.DeleteSecRuleResponse, error) {
	_, err := authz.Owned(ctx, srv.authz, srv.secRuleRepo.Get,
		"sec rule", req.GetId())
	if err != nil {
		return nil, err
	}

	if err = srv.secRuleRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}

	return &securitypb.DeleteSecRuleResponse{}, nil
}

func (srv *SecurityService) ListSecRules(ctx context.Context,
	req *securitypb.ListSecRulesRequest,
) (*securitypb.ListSecRulesResponse, error) {
	req, ok, err := authz.Scoped(ctx, srv.authz, req)
	if err != nil || !ok {
		return &securitypb.ListSecRulesResponse{}, err
	}

	dbRBs, total, err := srv.secRuleRepo.List(ctx, req)
	if err != nil {
		return nil, err
	}

	var rbs []*securitypb.SecRule
	for _, dbRB := range dbRBs {
		rbs = append(rbs, srv.mapSecRule(ctx, dbRB))
	}

	return &securitypb.ListSecRulesResponse{
		Secrules: rbs,
		Total:    total,
	}, nil
}

// GetConditionSchema returns the conditions szrule.ValidateExpression
// accepts, the console builds its expression editor from it.
func (srv *SecurityService) GetConditionSchema(_ context.Context,
	_ *securitypb.GetConditionSchemaRequest,
) (*securitypb.GetConditionSchemaResponse, error) {
	return &securitypb.GetConditionSchemaResponse{
		Schema: szrule.Schema(),
	}, nil
}

func (srv *SecurityService) Status(_ context.Context,
	_ *securitypb.StatusRequest,
) (*securitypb.StatusResponse, error) {
	return &securitypb.StatusResponse{Msg: "OK"}, nil
}

func validateSecRule(rule *securitypb.SecRule) error {
	if rule == nil {
		return szerror.StatusInvalidArgumentF("secrule is required")
	}

	if err := rowsize.CheckRule(rule, rule.GetActionParams()); err != nil {
		return err
	}

	return validateExpr(rule.GetExpr())
}

// validateExpr rejects an expression with a condition outside of
// szrule.Schema: the edge would never match it.
func validateExpr(expr *secpb.Expression) error {
	if err := szrule.ValidateExpression(expr); err != nil {
		return szerror.StatusInvalidArgumentF("expr: %v", err)
	}

	return nil
}
