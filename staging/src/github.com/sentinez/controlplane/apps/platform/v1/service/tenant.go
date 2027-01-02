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

package platformsvc

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/proto"
)

// ListTenant implements platformpb.PlatformServiceServer.
func (svc *Service) ListTenant(ctx context.Context,
	req *platformpb.ListTenantRequest) (*platformpb.ListTenantResponse, error) {

	scope, err := svc.authz.TenantIds(ctx, req.GetIds())
	if err != nil {
		return nil, err
	}

	if scope.None {
		return &platformpb.ListTenantResponse{}, nil
	}

	scoped := proto.CloneOf(req)
	scoped.Ids = scope.Ids

	return svc.tenant.List(ctx, scoped)
}

// GetTenant implements platformpb.PlatformServiceServer.
func (svc *Service) GetTenant(ctx context.Context,
	req *platformpb.GetTenantRequest) (*platformpb.GetTenantResponse, error) {

	err := svc.authz.RequireTenant(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	tenant, err := svc.getTenant(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	return &platformpb.GetTenantResponse{Tenant: tenant}, nil
}

// CreateTenant implements platformpb.PlatformServiceServer. The caller, taken
// from the bearer token, becomes the first admin of the new tenant.
func (svc *Service) CreateTenant(ctx context.Context,
	req *platformpb.CreateTenantRequest,
) (*platformpb.CreateTenantResponse, error) {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	userId, err := auth.RequireUser()
	if err != nil {
		return nil, err
	}

	plan, err := svc.newTenantPlan(ctx, req.GetPlan())
	if err != nil {
		return nil, err
	}

	tenant, err := svc.createTenantWithOwner(ctx, &platformpb.Tenant{
		Name:        req.GetName(),
		Description: req.GetDescription(),
		Plan:        plan,
	}, userId)
	if err != nil {
		return nil, err
	}

	return &platformpb.CreateTenantResponse{Tenant: tenant}, nil
}

// newTenantPlan returns the plan a new tenant starts on. A tenant starts
// free, as the plan is what it pays for and only a super admin changes it
// (see UpdateTenant): only it may create one on another plan.
func (svc *Service) newTenantPlan(ctx context.Context,
	plan typepb.Plan) (typepb.Plan, error) {
	if plan == typepb.Plan_PLAN_UNSPECIFIED ||
		plan == typepb.Plan_PLAN_FREE {
		return typepb.Plan_PLAN_FREE, nil
	}

	super, err := svc.authz.IsSuperAdmin(ctx)
	if err != nil {
		return 0, err
	}

	if !super {
		return 0, szerror.StatusForbiddenF(
			"a tenant starts on the free plan")
	}

	return plan, nil
}

// createTenantWithOwner creates tenant and makes userId its admin in one
// transaction, so a tenant never exists without a member.
func (svc *Service) createTenantWithOwner(ctx context.Context,
	tenant *platformpb.Tenant, userId string) (*platformpb.Tenant, error) {

	var created *platformpb.Tenant

	err := svc.tx.Do(ctx, func(ctx context.Context) error {
		var err error

		created, err = svc.tenant.Create(ctx, tenant)
		if err != nil {
			return fmt.Errorf("tenant.Create: %w", err)
		}

		_, err = svc.member.Create(ctx, &platformpb.Member{
			UserId:   userId,
			TenantId: created.GetId(),
			Roles:    []typepb.Role{typepb.Role_ROLE_ADMIN},
		})
		if err != nil {
			return fmt.Errorf("member.Create: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}

// EnsureSentinezTenant creates the tenant that runs the platform when it is
// missing, without a member: EnsureSuperAdmin of IAM adds the first one.
func (svc *Service) EnsureSentinezTenant(ctx context.Context) error {
	_, err := svc.tenant.Get(ctx, authz.SentinezTenantId)
	if err == nil {
		return nil
	}
	if !szerror.IsNotFound(err) {
		return fmt.Errorf("tenant.Get: %w", err)
	}

	// an upsert: another apiserver may be starting too
	err = svc.tenant.Upsert(ctx, &platformpb.Tenant{
		Id:   authz.SentinezTenantId,
		Name: "sentinez",
		Plan: typepb.Plan_PLAN_PRO,
	})
	if err != nil {
		return fmt.Errorf("tenant.Upsert: %w", err)
	}

	return nil
}

// _tenantUpdatable the fields of a tenant UpdateTenant writes.
var _tenantUpdatable = []string{
	platformpb.Tenant_Name, platformpb.Tenant_Description,
	platformpb.Tenant_Plan,
}

// errNoPlan a tenant updated without a plan.
var errNoPlan = szerror.StatusInvalidArgumentF("tenant.plan is required")

// UpdateTenant implements platformpb.PlatformServiceServer.
func (svc *Service) UpdateTenant(ctx context.Context,
	req *platformpb.UpdateTenantRequest,
) (*platformpb.UpdateTenantResponse, error) {

	tenant, err := svc.getTenant(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(tenant)
	paths, err := protobuf.ApplyMask(tenant, req.GetTenant(),
		req.GetUpdateMask(), _tenantUpdatable...)
	if err != nil {
		return nil, err
	}

	// the plan is what the tenant pays for: its admins do not pick it
	if tenant.GetPlan() != before.GetPlan() {
		err = svc.authz.RequireTenantRole(ctx, req.GetId(), authz.Billing)
	} else {
		err = svc.authz.RequireTenant(ctx, req.GetId())
	}
	if err != nil {
		return nil, err
	}

	if tenant.GetPlan() == typepb.Plan_PLAN_UNSPECIFIED {
		return nil, errNoPlan
	}

	if err = svc.tenant.Update(ctx, tenant, paths); err != nil {
		return nil, fmt.Errorf("tenant.Update: %w", err)
	}

	auditchange.Set(ctx, before, tenant, paths)

	return &platformpb.UpdateTenantResponse{}, nil
}

// DeleteTenant implements platformpb.PlatformServiceServer. The tenant that
// runs the platform stays.
func (svc *Service) DeleteTenant(ctx context.Context,
	req *platformpb.DeleteTenantRequest,
) (*platformpb.DeleteTenantResponse, error) {

	err := svc.authz.RequireTenant(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	if req.GetId() == authz.SentinezTenantId {
		return nil, szerror.StatusForbiddenF(
			"tenant %s runs the platform: it can not be deleted", req.GetId())
	}

	if _, err = svc.getTenant(ctx, req.GetId()); err != nil {
		return nil, err
	}

	if err = svc.tenant.Delete(ctx, req.GetId()); err != nil {
		return nil, fmt.Errorf("tenant.Delete: %w", err)
	}

	return &platformpb.DeleteTenantResponse{}, nil
}

// getTenant returns the tenant, or a NotFound status when it is missing.
func (svc *Service) getTenant(
	ctx context.Context, id string) (*platformpb.Tenant, error) {

	tenant, err := svc.tenant.Get(ctx, id)
	if szerror.IsNotFound(err) {
		return nil, szerror.StatusNotFoundF("tenant not found: id=%s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("tenant.Get: %w", err)
	}

	return tenant, nil
}
