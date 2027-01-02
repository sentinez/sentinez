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

package authz

import (
	"context"
	"slices"

	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/proto"
)

// SentinezTenantId is the tenant that runs the platform, the back office of
// the others: what a role of a member lets it do there, it may do in every
// tenant. It alone has super admins, and only they change its members.
const SentinezTenantId = "tnt_sentinez"

const _superAdmin = typepb.Role_ROLE_SUPER_ADMIN

// IsSuperAdmin reports whether the caller is a super admin, for what no role
// of x_method tells.
func (a *Authorizer) IsSuperAdmin(ctx context.Context) (bool, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return false, err
	}

	members, err := a.membersOf(ctx, auth)
	if err != nil {
		return false, err
	}

	return anySuperAdmin(members), nil
}

// HasSuperAdmin reports whether the platform has a super admin.
func (a *Authorizer) HasSuperAdmin(ctx context.Context) (bool, error) {
	members, err := a.listMembers(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{SentinezTenantId},
	})

	return anySuperAdmin(members), err
}

// anySuperAdmin reports whether one of members, which listMembers read, is a
// super admin.
func anySuperAdmin(members []*platformpb.Member) bool {
	return slices.ContainsFunc(members, func(m *platformpb.Member) bool {
		return slices.Contains(m.GetRoles(), _superAdmin)
	})
}

// RolesIn returns the roles a member of the tenant stored with roles has: a
// super admin is one in SentinezTenantId only.
func RolesIn(tenantId string, roles []typepb.Role) []typepb.Role {
	if tenantId == SentinezTenantId || !slices.Contains(roles, _superAdmin) {
		return roles
	}

	return slices.DeleteFunc(slices.Clone(roles),
		func(role typepb.Role) bool { return role == _superAdmin })
}

// withRolesIn returns members with the roles of RolesIn; the ones it changes
// are copies.
func withRolesIn(members []*platformpb.Member) []*platformpb.Member {
	out := slices.Clone(members)
	for i, member := range out {
		roles := RolesIn(member.GetTenantId(), member.GetRoles())
		if len(roles) != len(member.GetRoles()) {
			out[i] = proto.CloneOf(member)
			out[i].Roles = roles
		}
	}

	return out
}

// reaches reports whether member acts in the tenant: in its own, and in
// every one for a member of SentinezTenantId.
func reaches(member *platformpb.Member, tenantId string) bool {
	return member.GetTenantId() == tenantId ||
		member.GetTenantId() == SentinezTenantId
}

// reachesAll reports whether one of members acts in every tenant.
func reachesAll(members []*platformpb.Member) bool {
	return slices.ContainsFunc(members, func(m *platformpb.Member) bool {
		return m.GetTenantId() == SentinezTenantId
	})
}
