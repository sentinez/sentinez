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
	"testing"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/auditowner"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_partner   = typepb.Role_ROLE_PARTNER
	_associate = typepb.Role_ROLE_ASSOCIATE
	_member    = typepb.Role_ROLE_MEMBER
	_leader    = typepb.Role_ROLE_LEADER
	_tadmin    = typepb.Role_ROLE_ADMIN
	_super     = typepb.Role_ROLE_SUPER_ADMIN
)

// The methods of the tests: associates read, leaders write the resources
// and admins manage the tenant.
var (
	_read   = platformpb.GetPlatformServiceGetResource()
	_write  = platformpb.GetPlatformServiceUpdateResource()
	_manage = platformpb.GetPlatformServiceUpdateTenant()
	_global = platformpb.GetPlatformServiceCreateEdgeCluster()
	// _globalRead what it returns belongs to no tenant
	_globalRead = platformpb.GetPlatformServiceListEdgeNode()
)

// fakeMembers filters like the member repo: an empty filter matches all.
type fakeMembers struct {
	members []*platformpb.Member
	calls   int
}

func (f *fakeMembers) List(_ context.Context, req *platformpb.ListMemberRequest,
) (*platformpb.ListMemberResponse, error) {
	f.calls++

	var found []*platformpb.Member
	for _, m := range f.members {
		inTenants := len(req.GetTenantIds()) == 0 ||
			slices.Contains(req.GetTenantIds(), m.GetTenantId())
		isUser := req.GetUserId() == "" || req.GetUserId() == m.GetUserId()
		if inTenants && isUser {
			found = append(found, m)
		}
	}

	return &platformpb.ListMemberResponse{Members: found}, nil
}

type fakeResources struct{ resources []*platformpb.Resource }

func (f *fakeResources) Get(_ context.Context, id string,
) (*platformpb.Resource, error) {
	for _, r := range f.resources {
		if r.GetId() == id {
			return r, nil
		}
	}

	return nil, szerror.ErrNotFound
}

func (f *fakeResources) List(_ context.Context,
	req *platformpb.ListResourceRequest,
) (*platformpb.ListResourceResponse, error) {
	var found []*platformpb.Resource
	for _, r := range f.resources {
		if len(req.GetTenantIds()) == 0 ||
			slices.Contains(req.GetTenantIds(), r.GetTenantId()) {
			found = append(found, r)
		}
	}

	return &platformpb.ListResourceResponse{Resources: found}, nil
}

func member(userId, tenantId string, role typepb.Role) *platformpb.Member {
	return &platformpb.Member{
		UserId: userId, TenantId: tenantId, Roles: []typepb.Role{role},
	}
}

func resource(id, tenantId string) *platformpb.Resource {
	return &platformpb.Resource{Id: id, TenantId: tenantId}
}

// newAuthorizer has user_1 as leader of tnt_a and associate of tnt_b, user_2
// as admin of tnt_a, and user_3 in tnt_c.
func newAuthorizer() (*Authorizer, *fakeMembers) {
	members := &fakeMembers{members: []*platformpb.Member{
		member("user_1", "tnt_a", _leader),
		member("user_1", "tnt_b", _associate),
		member("user_2", "tnt_a", _tadmin),
		member("user_3", "tnt_c", _tadmin),
	}}
	resources := &fakeResources{resources: []*platformpb.Resource{
		resource("rsrc_a1", "tnt_a"),
		resource("rsrc_a2", "tnt_a"),
		resource("rsrc_b1", "tnt_b"),
		resource("rsrc_c1", "tnt_c"),
	}}

	return New(members, resources), members
}

func asUser(userId string) context.Context {
	return reading(headerstest.User(context.Background(), userId))
}

// reading is ctx in a call every role may make.
func reading(ctx context.Context) context.Context {
	return WithMethod(ctx, _read)
}

func asAdmin() context.Context {
	return headerstest.Admin(context.Background())
}

func TestRequireTenant(t *testing.T) {
	tests := []struct {
		name       string
		giveCtx    context.Context
		giveTenant string
		giveMethod *typepb.XMethod
		wantCode   codes.Code
	}{
		{"associate reads", asUser("user_1"), "tnt_b", _read, codes.OK},
		{"leader writes", asUser("user_1"), "tnt_a", _write, codes.OK},
		{"associate can not write", asUser("user_1"), "tnt_b", _write,
			codes.PermissionDenied},
		{"leader can not manage", asUser("user_1"), "tnt_a", _manage,
			codes.PermissionDenied},
		{"outsider sees nothing", asUser("user_1"), "tnt_c", _read,
			codes.NotFound},
		{"undeclared method", asUser("user_1"), "tnt_a", nil,
			codes.PermissionDenied},
		{"admin site", asAdmin(), "tnt_c", _manage, codes.OK},
		{"no user in the token", asUser(""), "tnt_a", _read,
			codes.Unauthenticated},
		{"no caller", context.Background(), "tnt_a", _read,
			codes.Unauthenticated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			err := az.RequireTenant(
				WithMethod(tt.giveCtx, tt.giveMethod), tt.giveTenant)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestRequireTenant_AdminReadsNoMember(t *testing.T) {
	az, members := newAuthorizer()

	require.NoError(t, az.RequireTenant(asAdmin(), "tnt_a"))
	assert.Zero(t, members.calls)
}

func TestRequireAny_SuperAdmin(t *testing.T) {
	tests := []struct {
		name     string
		giveCtx  context.Context
		wantCode codes.Code
	}{
		{"super admin of a tenant", asUser("user_9"), codes.OK},
		{"admin site", asAdmin(), codes.OK},
		{"tenant admin", asUser("user_2"), codes.PermissionDenied},
		{"leader", asUser("user_1"), codes.PermissionDenied},
		{"no membership", asUser("user_8"), codes.PermissionDenied},
		{"no user in the token", asUser(""), codes.Unauthenticated},
		{"no caller", context.Background(), codes.Unauthenticated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, members := newAuthorizer()
			members.members = append(members.members,
				member("user_9", "tnt_d", _super))

			for _, method := range []*typepb.XMethod{_global, _globalRead} {
				_, err := az.RequireAny(tt.giveCtx, method)
				assert.Equal(t, tt.wantCode, status.Code(err), "%v", method)
			}
		})
	}
}

func TestRequireAny_NoMembershipReads(t *testing.T) {
	az, _ := newAuthorizer()

	_, err := az.RequireAny(asUser("user_8"), _read)

	assert.NoError(t, err, "what belongs to the tenants: it finds nothing")
}

func TestRequireResource(t *testing.T) {
	tests := []struct {
		name         string
		giveCtx      context.Context
		giveResource string
		giveMethod   *typepb.XMethod
		wantCode     codes.Code
	}{
		{"leader writes", asUser("user_1"), "rsrc_a1", _write, codes.OK},
		{"associate can not write", asUser("user_1"), "rsrc_b1", _write,
			codes.PermissionDenied},
		{"outsider", asUser("user_1"), "rsrc_c1", _read, codes.NotFound},
		{"missing", asUser("user_1"), "rsrc_x", _read, codes.NotFound},
		{"admin site", asAdmin(), "rsrc_c1", _write, codes.OK},
		{"admin site, missing", asAdmin(), "rsrc_x", _read,
			codes.NotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			_, err := az.RequireResource(
				WithMethod(tt.giveCtx, tt.giveMethod), tt.giveResource)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestRequireResource_Returns(t *testing.T) {
	az, _ := newAuthorizer()

	got, err := az.RequireResource(asUser("user_1"), "rsrc_a2")

	require.NoError(t, err)
	assert.Equal(t, "tnt_a", got.GetTenantId())
}

func TestRequireGrant(t *testing.T) {
	tests := []struct {
		name     string
		giveCtx  context.Context
		giveRole typepb.Role
		wantCode codes.Code
	}{
		{"admin gives leader", asUser("user_2"), _leader, codes.OK},
		{"admin gives admin", asUser("user_2"), _tadmin, codes.OK},
		{"admin can not give super admin", asUser("user_2"), _super,
			codes.PermissionDenied},
		{"leader can not manage", asUser("user_1"), _member,
			codes.PermissionDenied},
		{"admin site gives super admin", asAdmin(), _super,
			codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			err := az.RequireGrant(WithMethod(tt.giveCtx, _manage), "tnt_a",
				[]typepb.Role{tt.giveRole})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestTenantIds(t *testing.T) {
	tests := []struct {
		name          string
		giveCtx       context.Context
		giveRequested []string
		wantIds       []string
		wantNone      bool
	}{
		{"all of the caller", asUser("user_1"), nil,
			[]string{"tnt_a", "tnt_b"}, false},
		{"a part of them", asUser("user_1"), []string{"tnt_b"},
			[]string{"tnt_b"}, false},
		{"drops the foreign one", asUser("user_1"),
			[]string{"tnt_a", "tnt_c"}, []string{"tnt_a"}, false},
		{"only a foreign one", asUser("user_1"), []string{"tnt_c"}, nil, true},
		{"no membership", asUser("user_9"), nil, nil, true},
		{"admin site, unfiltered", asAdmin(), nil, nil, false},
		{"admin site, filtered", asAdmin(), []string{"tnt_c"},
			[]string{"tnt_c"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			got, err := az.TenantIds(tt.giveCtx, tt.giveRequested)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantIds, got.Ids)
			assert.Equal(t, tt.wantNone, got.None)
		})
	}
}

func TestResourceIds(t *testing.T) {
	tests := []struct {
		name          string
		giveCtx       context.Context
		giveRequested []string
		wantIds       []string
		wantNone      bool
	}{
		{"all of the caller", asUser("user_1"), nil,
			[]string{"rsrc_a1", "rsrc_a2", "rsrc_b1"}, false},
		{"drops the foreign one", asUser("user_1"),
			[]string{"rsrc_a1", "rsrc_c1"}, []string{"rsrc_a1"}, false},
		{"only a foreign one", asUser("user_1"), []string{"rsrc_c1"}, nil,
			true},
		{"no membership", asUser("user_9"), nil, nil, true},
		{"admin site", asAdmin(), nil, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			got, err := az.ResourceIds(tt.giveCtx, tt.giveRequested)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantIds, got.Ids)
			assert.Equal(t, tt.wantNone, got.None)
		})
	}
}

func TestScopes_NoUserInToken(t *testing.T) {
	az, _ := newAuthorizer()

	_, tenantErr := az.TenantIds(asUser(""), nil)
	_, resourceErr := az.ResourceIds(asUser(""), nil)

	assert.Equal(t, codes.Unauthenticated, status.Code(tenantErr))
	assert.Equal(t, codes.Unauthenticated, status.Code(resourceErr))
}

func TestCoMemberUserIds(t *testing.T) {
	az, _ := newAuthorizer()

	got, err := az.CoMemberUserIds(asUser("user_1"))

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"user_1", "user_2"}, got)
}

func TestCoMemberUserIds_NoMembership(t *testing.T) {
	az, _ := newAuthorizer()

	got, err := az.CoMemberUserIds(asUser("user_9"))

	require.NoError(t, err)
	assert.Equal(t, []string{"user_9"}, got)
}

func TestScoped(t *testing.T) {
	tests := []struct {
		name          string
		giveCtx       context.Context
		giveRequested []string
		wantIds       []string
	}{
		{"fills in all of the caller", asUser("user_1"), nil,
			[]string{"rsrc_a1", "rsrc_a2", "rsrc_b1"}},
		{"drops the foreign one", asUser("user_1"),
			[]string{"rsrc_a1", "rsrc_c1"}, []string{"rsrc_a1"}},
		{"admin site keeps it", asAdmin(), []string{"rsrc_c1"},
			[]string{"rsrc_c1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()
			give := &securitypb.ListSecRulesRequest{
				ResourceIds: tt.giveRequested,
			}

			got, ok, err := Scoped(tt.giveCtx, az, give)

			require.NoError(t, err)
			assert.True(t, ok)
			assert.ElementsMatch(t, tt.wantIds, got.GetResourceIds())
		})
	}
}

func TestScoped_DoesNotChangeTheRequest(t *testing.T) {
	az, _ := newAuthorizer()
	give := &securitypb.ListSecRulesRequest{
		ResourceIds: []string{"rsrc_a1", "rsrc_c1"},
	}

	_, _, err := Scoped(asUser("user_1"), az, give)

	require.NoError(t, err)
	assert.Equal(t, []string{"rsrc_a1", "rsrc_c1"}, give.GetResourceIds())
}

func TestScoped_NothingToSee(t *testing.T) {
	az, _ := newAuthorizer()
	give := &securitypb.ListSecRulesRequest{ResourceIds: []string{"rsrc_c1"}}

	_, ok, err := Scoped(asUser("user_1"), az, give)

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestScopedTenants(t *testing.T) {
	az, _ := newAuthorizer()
	give := &platformpb.ListMemberRequest{TenantIds: []string{"tnt_a", "tnt_c"}}

	got, ok, err := ScopedTenants(asUser("user_1"), az, give)

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []string{"tnt_a"}, got.GetTenantIds())
	assert.Equal(t, []string{"tnt_a", "tnt_c"}, give.GetTenantIds())
}

func TestScopedTenantless(t *testing.T) {
	az, _ := newAuthorizer()
	give := &analyticpb.ListAuditLogsRequest{
		TenantIds: []string{"tnt_a"}, WithoutTenant: true,
	}

	got, ok, err := ScopedTenantless(asAdmin(), az, give)

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []string{""}, got.GetTenantIds())
}

func TestScopedTenantless_UserDenied(t *testing.T) {
	az, _ := newAuthorizer()
	give := &analyticpb.ListAuditLogsRequest{WithoutTenant: true}

	_, ok, err := ScopedTenantless(asUser("user_1"), az, give)

	assert.False(t, ok)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestScopedTenantless_WithTenant(t *testing.T) {
	az, _ := newAuthorizer()
	give := &analyticpb.ListAuditLogsRequest{
		TenantIds: []string{"tnt_a", "tnt_c"},
	}

	got, ok, err := ScopedTenantless(asUser("user_1"), az, give)

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []string{"tnt_a"}, got.GetTenantIds())
}

func TestRequireOwner(t *testing.T) {
	tests := []struct {
		name     string
		giveCtx  context.Context
		giveRsrc string
		wantCode codes.Code
	}{
		{"leader writes", asUser("user_1"), "rsrc_a1", codes.OK},
		{"outsider", asUser("user_1"), "rsrc_c1", codes.NotFound},
		{"admin site", asAdmin(), "rsrc_c1", codes.OK},
		{"admin site, resource gone", asAdmin(), "rsrc_x", codes.OK},
		{"resource gone", asUser("user_1"), "rsrc_x", codes.NotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			err := az.RequireOwner(WithMethod(tt.giveCtx, _write),
				&typepb.Owner{ResourceId: tt.giveRsrc})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestRequireOwnerRecordsOwner(t *testing.T) {
	ctx, owner := auditowner.With(headerstest.Admin(context.Background()))

	err := New(nil, nil).RequireOwner(ctx,
		&typepb.Owner{TenantId: "tnt_1", ResourceId: "rsrc_1"})

	require.NoError(t, err)
	tenantId, resourceId := owner.Ids()
	assert.Equal(t, "tnt_1", tenantId)
	assert.Equal(t, "rsrc_1", resourceId)
}
