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

	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/pkg/szerror"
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

	err = svc.authz.RequireTenant(ctx, member.GetTenantId(), authz.Read)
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

	existing, err := svc.member.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{req.GetTenantId()},
		UserId:    req.GetUserId(),
	})
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	if len(existing.GetMembers()) != 0 {
		return nil, szerror.StatusAlreadyExistsF(
			"member already exists: user_id=%s tenant_id=%s",
			req.GetUserId(), req.GetTenantId())
	}

	member, err := svc.member.Create(ctx, &platformpb.Member{
		UserId:   req.GetUserId(),
		TenantId: req.GetTenantId(),
		Roles:    req.GetRoles(),
	})
	if err != nil {
		return nil, fmt.Errorf("member.Create: %w", err)
	}

	return &platformpb.CreateMemberResponse{Member: member}, nil
}

// UpdateMember implements platformpb.PlatformServiceServer.
func (svc *Service) UpdateMember(ctx context.Context,
	req *platformpb.UpdateMemberRequest,
) (*platformpb.UpdateMemberResponse, error) {

	member, err := svc.getMember(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	// the caller must outrank the roles taken away as well as the new ones
	roles := append(slices.Clone(member.GetRoles()), req.GetRoles()...)
	err = svc.authz.RequireGrant(ctx, member.GetTenantId(), roles)
	if err != nil {
		return nil, err
	}

	// an update without roles leaves them as they are
	if len(req.GetRoles()) != 0 {
		err = svc.keepAdmin(ctx, member, req.GetRoles())
		if err != nil {
			return nil, err
		}
	}

	err = svc.member.Update(ctx, &platformpb.Member{
		Id:    req.GetId(),
		Roles: req.GetRoles(),
	})
	if err != nil {
		return nil, fmt.Errorf("member.Update: %w", err)
	}

	recordRoles(ctx, member, req.GetRoles())

	return &platformpb.UpdateMemberResponse{}, nil
}

// recordRoles records on the audit log of ctx that the roles of member
// became roles; nothing when roles is empty, leaving them as they are.
func recordRoles(ctx context.Context, member *platformpb.Member,
	roles []typepb.Role) {
	if len(roles) == 0 {
		return
	}

	after := &platformpb.Member{Id: member.GetId(), Roles: roles}
	auditchange.Set(ctx, &platformpb.Member{
		Id: member.GetId(), Roles: member.GetRoles(),
	}, after, []string{platformpb.Member_Roles})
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
// tenant without an admin can not be managed any more.
func (svc *Service) keepAdmin(ctx context.Context, member *platformpb.Member,
	newRoles []typepb.Role) error {

	manage := authz.Rank(authz.Manage)
	if authz.RankOf(member.GetRoles()) < manage {
		return nil
	}

	if authz.RankOf(newRoles) >= manage {
		return nil
	}

	resp, err := svc.member.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{member.GetTenantId()},
	})
	if err != nil {
		return fmt.Errorf("member.List: %w", err)
	}

	for _, other := range resp.GetMembers() {
		if other.GetId() != member.GetId() &&
			authz.RankOf(other.GetRoles()) >= manage {

			return nil
		}
	}

	return szerror.StatusForbiddenF(
		"the last admin of tenant %s can not lose the role",
		member.GetTenantId())
}
