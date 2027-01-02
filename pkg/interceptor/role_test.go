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

package interceptor

import (
	"context"
	"slices"
	"testing"

	"github.com/sentinez/common/szsecurity/perms"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_security     = "/sentinez.apps.security.v1.SecurityService/"
	_getRule      = _security + "GetSecRule"
	_deleteRule   = _security + "DeleteSecRule"
	_platform     = "/sentinez.apps.platform.v1.PlatformService/"
	_deleteMember = _platform + "DeleteMember"
	_createTenant = _platform + "CreateTenant"
)

// memberships answers every user with the same ones, counting the reads.
type memberships struct {
	members []*platformpb.Member
	reads   int
}

func (m *memberships) List(context.Context, *platformpb.ListMemberRequest,
) (*platformpb.ListMemberResponse, error) {
	m.reads++

	return &platformpb.ListMemberResponse{Members: m.members}, nil
}

func in(tenantId string, role typepb.Role) *platformpb.Member {
	return &platformpb.Member{
		TenantId: tenantId, Roles: []typepb.Role{role}}
}

// partner is a partner of tnt_a with permissions on the security rules.
func partner(permissions ...typepb.Permission) *platformpb.Member {
	m := in("tnt_a", typepb.Role_ROLE_PARTNER)
	m.PartnerAccess = &typepb.PartnerAccess{Grants: []*typepb.FeatureGrant{{
		Feature:     typepb.Feature_FEATURE_SEC_RULE,
		Permissions: permissions,
	}}}

	return m
}

func rolesOf(members ...*platformpb.Member) RoleChecker {
	return authz.New(&memberships{members: members}, nil)
}

// associate checks every user as an associate of tnt_a.
func associate() RoleChecker {
	return rolesOf(in("tnt_a", typepb.Role_ROLE_ASSOCIATE))
}

// both runs fullMethod through the unary then the stream interceptor.
func both(ctx context.Context, t *testing.T, roles RoleChecker,
	fullMethod string) codes.Code {
	t.Helper()

	_, err := Authorize(roles)(ctx, nil,
		&grpc.UnaryServerInfo{FullMethod: fullMethod},
		func(context.Context, any) (any, error) { return nil, nil })
	streamErr := AuthorizeStream(roles)(nil, fakeStream{ctx: ctx},
		&grpc.StreamServerInfo{FullMethod: fullMethod},
		func(any, grpc.ServerStream) error { return nil })
	assert.Equal(t, status.Code(err), status.Code(streamErr))

	return status.Code(err)
}

var _roleTests = []struct {
	name       string
	give       RoleChecker
	giveMethod string
	want       codes.Code
}{
	{"associate reads", associate(), _getRule, codes.OK},
	{"associate can not write", associate(), _deleteRule,
		codes.PermissionDenied},
	{"member writes a rule", rolesOf(in("tnt_a", typepb.Role_ROLE_MEMBER)),
		_deleteRule, codes.OK},
	{"leader can not manage", rolesOf(in("tnt_a", typepb.Role_ROLE_LEADER)),
		_deleteMember, codes.PermissionDenied},
	{"admin manages", rolesOf(in("tnt_a", typepb.Role_ROLE_ADMIN)),
		_deleteMember, codes.OK},
	{"role in another tenant", rolesOf(
		in("tnt_a", typepb.Role_ROLE_ASSOCIATE),
		in("tnt_b", typepb.Role_ROLE_LEADER)), _deleteRule, codes.OK},
	{"no tenant reads", rolesOf(), _getRule, codes.OK},
	{"no tenant can not write", rolesOf(), _deleteRule,
		codes.PermissionDenied},
	{"no tenant creates one", rolesOf(), _createTenant, codes.OK},
	{"partner by default", rolesOf(partner()), _getRule,
		codes.PermissionDenied},
	{"partner switched on", rolesOf(partner(
		typepb.Permission_PERMISSION_WRITE)), _deleteRule, codes.OK},
	{"partner of another permission", rolesOf(partner(
		typepb.Permission_PERMISSION_READ)), _deleteRule,
		codes.PermissionDenied},
	{"admin can not delete a user", rolesOf(
		in(authz.SentinezTenantId, typepb.Role_ROLE_ADMIN)), _deleteUser,
		codes.PermissionDenied},
	{"super admin deletes a user", rolesOf(
		in(authz.SentinezTenantId, typepb.Role_ROLE_SUPER_ADMIN)),
		_deleteUser, codes.OK},
	{"super admin of another tenant", rolesOf(
		in("tnt_a", typepb.Role_ROLE_SUPER_ADMIN)), _deleteUser,
		codes.PermissionDenied},
	{"super admin is no service", rolesOf(
		in(authz.SentinezTenantId, typepb.Role_ROLE_SUPER_ADMIN)), _sync,
		codes.PermissionDenied},
	{"no checker", nil, _getRule, codes.PermissionDenied},
	{"no checker, no role needed", nil, _createTenant, codes.OK},
	{"undeclared method", associate(), "/sentinez.none.v1.None/None",
		codes.PermissionDenied},
}

func TestRoles(t *testing.T) {
	for _, tt := range _roleTests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := headerstest.User(t.Context(), "user_1")

			assert.Equal(t, tt.want, both(ctx, t, tt.give, tt.giveMethod))
		})
	}
}

func TestRolesDoNotBindTheServices(t *testing.T) {
	members := &memberships{}
	roles := authz.New(members, nil)

	assert.Equal(t, codes.OK,
		both(headers.WithService(t.Context(), "edge"), t, roles, _sync))
	assert.Zero(t, members.reads)
}

// TestMembershipsReadOnce: a unary call reads the memberships once for all
// its checks, a stream reads them again at each one.
func TestMembershipsReadOnce(t *testing.T) {
	members := &memberships{members: []*platformpb.Member{
		in("tnt_a", typepb.Role_ROLE_ASSOCIATE)}}
	az := authz.New(members, nil)
	ctx := headerstest.User(t.Context(), "user_1")

	_, err := Authorize(az)(ctx, nil,
		&grpc.UnaryServerInfo{FullMethod: _getRule},
		func(ctx context.Context, _ any) (any, error) {
			return nil, az.RequireTenant(ctx, "tnt_a")
		})
	assert.NoError(t, err)
	assert.Equal(t, 1, members.reads)

	err = AuthorizeStream(az)(nil, fakeStream{ctx: ctx},
		&grpc.StreamServerInfo{FullMethod: _getRule},
		func(_ any, ss grpc.ServerStream) error {
			return az.RequireTenant(ss.Context(), "tnt_a")
		})
	assert.NoError(t, err)
	assert.Equal(t, 3, members.reads)
}

// TestGrantable keeps perms.Grantable in step with the methods: a
// permission can be switched on when some method needs it, and only then.
func TestGrantable(t *testing.T) {
	needed := map[typepb.Feature][]typepb.Permission{}
	_, protected := methods()
	for _, name := range protected {
		m := MethodOf(name)
		needed[m.GetFeature()] = append(
			needed[m.GetFeature()], m.GetPermission())
	}

	for f, name := range typepb.Feature_name {
		if f == 0 {
			continue
		}

		for p := range typepb.Permission_name {
			feature, permission := typepb.Feature(f), typepb.Permission(p)
			assert.Equal(t, slices.Contains(needed[feature], permission),
				perms.Grantable(feature, permission),
				"%s %s", name, permission)
		}
	}
}
