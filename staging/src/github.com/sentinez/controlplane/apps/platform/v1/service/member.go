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
	"slices"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szsecurity/perms"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// ListMember implements platformpb.PlatformServiceServer.
func (svc *Service) ListMember(ctx context.Context,
	req *platformpb.ListMemberRequest) (*platformpb.ListMemberResponse, error) {

	req, ok, err := authz.ScopedTenants(ctx, svc.authz, req)
	if err != nil || !ok {
		return &platformpb.ListMemberResponse{}, err
	}

	return svc.member.List(ctx, req)
}

// GetMember implements platformpb.PlatformServiceServer.
func (svc *Service) GetMember(ctx context.Context,
	req *platformpb.GetMemberRequest) (*platformpb.GetMemberResponse, error) {

	member, err := svc.getMember(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	err = svc.authz.RequireTenant(ctx, member.GetTenantId())
	if err != nil {
		return nil, err
	}

	return &platformpb.GetMemberResponse{Member: member}, nil
}

// CreateMember implements platformpb.PlatformServiceServer. A user can be a
// member of a tenant only once.
func (svc *Service) CreateMember(ctx context.Context,
	req *platformpb.CreateMemberRequest,
) (*platformpb.CreateMemberResponse, error) {

	err := svc.authz.RequireGrant(ctx, req.GetTenantId(), req.GetRoles())
	if err != nil {
		return nil, err
	}

	err = checkMember(req.GetTenantId(), req.GetRoles(),
		req.GetPartnerAccess())
	if err != nil {
		return nil, err
	}

	err = svc.requireNotMember(ctx, req.GetTenantId(), req.GetUserId())
	if err != nil {
		return nil, err
	}

	member, err := svc.member.Create(ctx, &platformpb.Member{
		UserId:        req.GetUserId(),
		TenantId:      req.GetTenantId(),
		Roles:         req.GetRoles(),
		PartnerAccess: req.GetPartnerAccess(),
	})
	if err != nil {
		return nil, fmt.Errorf("member.Create: %w", err)
	}

	return &platformpb.CreateMemberResponse{Member: member}, nil
}

// checkMember fails when a member of the tenant can not be given roles with
// access: a super admin is a member of the tenant that runs the platform.
func checkMember(tenantId string, roles []typepb.Role,
	access *typepb.PartnerAccess) error {
	if len(authz.RolesIn(tenantId, roles)) != len(roles) {
		return szerror.StatusInvalidArgumentF(
			"only a member of tenant %s can be a super admin",
			authz.SentinezTenantId)
	}

	return checkPartner(roles, access)
}

// requireNotMember fails with AlreadyExists when the user is a member of the
// tenant.
func (svc *Service) requireNotMember(ctx context.Context,
	tenantId, userId string) error {

	existing, err := svc.member.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{tenantId},
		UserId:    userId,
	})
	if err != nil {
		return fmt.Errorf("member.List: %w", err)
	}

	if len(existing.GetMembers()) != 0 {
		return szerror.StatusAlreadyExistsF(
			"member already exists: user_id=%s tenant_id=%s",
			userId, tenantId)
	}

	return nil
}

// UpdateMember implements platformpb.PlatformServiceServer.
func (svc *Service) UpdateMember(ctx context.Context,
	req *platformpb.UpdateMemberRequest,
) (*platformpb.UpdateMemberResponse, error) {

	member, err := svc.getMember(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	after, err := svc.memberAfter(ctx, member, req)
	if err != nil {
		return nil, err
	}

	if err = svc.member.Update(ctx, after); err != nil {
		return nil, fmt.Errorf("member.Update: %w", err)
	}

	auditchange.Set(ctx, member, after, []string{
		platformpb.Member_Roles, platformpb.Member_PartnerAccess})

	return &platformpb.UpdateMemberResponse{}, nil
}

// memberAfter returns what req makes of member, once checked that the
// caller may do it. A request without roles leaves them as they are.
func (svc *Service) memberAfter(ctx context.Context,
	member *platformpb.Member, req *platformpb.UpdateMemberRequest,
) (*platformpb.Member, error) {

	// the caller must outrank the roles taken away as well as the new ones
	both := append(slices.Clone(member.GetRoles()), req.GetRoles()...)
	err := svc.authz.RequireGrant(ctx, member.GetTenantId(), both)
	if err != nil {
		return nil, err
	}

	roles := member.GetRoles()
	if len(req.GetRoles()) != 0 {
		roles = req.GetRoles()
	}

	err = checkMember(member.GetTenantId(), roles, req.GetPartnerAccess())
	if err != nil {
		return nil, err
	}

	if err = svc.keepAdmin(ctx, member, roles); err != nil {
		return nil, err
	}

	return &platformpb.Member{
		Id:    member.GetId(),
		Roles: roles,
		PartnerAccess: accessAfter(
			roles, req.GetPartnerAccess(), member.GetPartnerAccess()),
	}, nil
}

// DeleteMember implements platformpb.PlatformServiceServer.
func (svc *Service) DeleteMember(ctx context.Context,
	req *platformpb.DeleteMemberRequest,
) (*platformpb.DeleteMemberResponse, error) {

	member, err := svc.getMember(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	err = svc.authz.RequireGrant(ctx, member.GetTenantId(), member.GetRoles())
	if err != nil {
		return nil, err
	}

	if err = svc.keepAdmin(ctx, member, nil); err != nil {
		return nil, err
	}

	if err = svc.member.Delete(ctx, req.GetId()); err != nil {
		return nil, fmt.Errorf("member.Delete: %w", err)
	}

	return &platformpb.DeleteMemberResponse{}, nil
}

// getMember returns the member, or a NotFound status when it is missing.
func (svc *Service) getMember(
	ctx context.Context, id string) (*platformpb.Member, error) {

	member, err := svc.member.Get(ctx, id)
	if szerror.IsNotFound(err) {
		return nil, szerror.StatusNotFoundF("member not found: id=%s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("member.Get: %w", err)
	}

	return member, nil
}

// keepAdmin fails when member is the last admin of its tenant and would stop
// being one: with newRoles that rank lower, or with none (a removal). A
// tenant without an admin can not be managed any more, but the one that runs
// the platform: the admin site manages it.
func (svc *Service) keepAdmin(ctx context.Context, member *platformpb.Member,
	newRoles []typepb.Role) error {

	tenantId := member.GetTenantId()
	if tenantId == authz.SentinezTenantId ||
		!manages(tenantId, member.GetRoles()) ||
		manages(tenantId, newRoles) {
		return nil
	}

	resp, err := svc.member.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{tenantId},
	})
	if err != nil {
		return fmt.Errorf("member.List: %w", err)
	}

	for _, other := range resp.GetMembers() {
		if other.GetId() != member.GetId() &&
			manages(tenantId, other.GetRoles()) {

			return nil
		}
	}

	return szerror.StatusForbiddenF(
		"the last admin of tenant %s can not lose the role", tenantId)
}

// manages reports whether a member of the tenant with roles manages it.
func manages(tenantId string, roles []typepb.Role) bool {
	return perms.RankOf(authz.RolesIn(tenantId, roles)) >=
		perms.Rank(authz.Manage)
}
