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
	"testing"

	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// withSentinez is newAuthorizer with a member of each role in the tenant that
// runs the platform, each named after it, and user_9 stored as a super
// admin of another tenant.
func withSentinez() *Authorizer {
	az, members := newAuthorizer()
	members.members = append(members.members,
		member("user_admin", SentinezTenantId, _tadmin),
		member("user_associate", SentinezTenantId, _associate),
		member("user_partner", SentinezTenantId, _partner),
		member("user_9", "tnt_d", _super),
	)

	return az
}

func TestRolesIn(t *testing.T) {
	give := []typepb.Role{_super, _leader}

	assert.Equal(t, give, RolesIn(SentinezTenantId, give))
	assert.Equal(t, []typepb.Role{_leader}, RolesIn("tnt_a", give))
	assert.Equal(t, []typepb.Role{_super, _leader}, give, "left as it is")
}

var _sentinezTenantCases = []struct {
	name       string
	giveUser   string
	giveTenant string
	giveMethod *typepb.XMethod
	wantCode   codes.Code
}{
	{"associate reads any tenant", "user_associate", "tnt_c", _read,
		codes.OK},
	{"associate writes none", "user_associate", "tnt_c", _write,
		codes.PermissionDenied},
	{"admin manages any tenant", "user_admin", "tnt_c", _manage,
		codes.OK},
	{"admin manages its own", "user_admin", SentinezTenantId, _manage,
		codes.OK},
	{"partner has nothing switched on", "user_partner", "tnt_c", _read,
		codes.PermissionDenied},
	{"super admin of another tenant is none", "user_9", "tnt_d", _read,
		codes.PermissionDenied},
	{"the tenant is closed to others", "user_2", SentinezTenantId,
		_read, codes.NotFound},
}

func TestSentinez_RequireTenant(t *testing.T) {
	for _, tt := range _sentinezTenantCases {
		t.Run(tt.name, func(t *testing.T) {
			az := withSentinez()
			ctx := WithMethod(asUser(tt.giveUser), tt.giveMethod)

			err := az.RequireTenant(ctx, tt.giveTenant)
			assert.Equal(t, tt.wantCode, status.Code(err))

			// the same through the memberships RequireAny keeps
			if ctx, err = az.RequireAny(ctx, tt.giveMethod); err == nil {
				err = az.RequireTenant(ctx, tt.giveTenant)
			}
			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestSentinez_TheHighestRoleCounts(t *testing.T) {
	az, members := newAuthorizer()
	members.members = append(members.members,
		member("user_1", SentinezTenantId, _associate))
	ctx := WithMethod(asUser("user_1"), _write)

	require.NoError(t, az.RequireTenant(ctx, "tnt_a"), "its leader")
	assert.Equal(t, codes.PermissionDenied,
		status.Code(az.RequireTenant(ctx, "tnt_c")))
}

func TestSentinez_Billing(t *testing.T) {
	tests := []struct {
		name     string
		giveUser string
		give     string
		wantCode codes.Code
	}{
		{"super admin, any tenant", "user_super", "tnt_c", codes.OK},
		{"admin", "user_admin", "tnt_c", codes.PermissionDenied},
		{"super admin of another tenant", "user_9", "tnt_d",
			codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := withSentinez().RequireTenantRole(
				WithMethod(asUser(tt.giveUser), _manage), tt.give, Billing)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestSentinez_Scopes(t *testing.T) {
	tests := []struct {
		name          string
		giveUser      string
		giveMethod    *typepb.XMethod
		giveRequested []string
		want          Scope
	}{
		{"all", "user_associate", _read, nil, Scope{}},
		{"the ones asked for", "user_associate", _read, []string{"x_c"},
			Scope{Ids: []string{"x_c"}}},
		{"none it may write", "user_associate", _write, nil,
			Scope{None: true}},
		{"none for a partner", "user_partner", _read, nil,
			Scope{None: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az := withSentinez()
			ctx := WithMethod(asUser(tt.giveUser), tt.giveMethod)

			tenants, err := az.TenantIds(ctx, tt.giveRequested)
			require.NoError(t, err)
			assert.Equal(t, tt.want, tenants)

			resources, err := az.ResourceIds(ctx, tt.giveRequested)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resources)
		})
	}
}

func TestSentinez_RequireGrant(t *testing.T) {
	tests := []struct {
		name       string
		giveCtx    context.Context
		giveTenant string
		giveRole   typepb.Role
		wantCode   codes.Code
	}{
		{"admin, in another tenant", asUser("user_admin"), "tnt_c",
			_tadmin, codes.OK},
		{"admin makes no super admin", asUser("user_admin"), "tnt_c",
			_super, codes.PermissionDenied},
		{"admin, in its own", asUser("user_admin"), SentinezTenantId,
			_associate, codes.PermissionDenied},
		{"super admin, in its own", asSuper(), SentinezTenantId,
			_associate, codes.OK},
		{"super admin makes another", asSuper(), SentinezTenantId,
			_super, codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := withSentinez().RequireGrant(
				WithMethod(tt.giveCtx, _manage), tt.giveTenant,
				[]typepb.Role{tt.giveRole})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// TestSentinez_TenantlessRows: no filter would match the rows of no tenant
// too, which only a super admin sees, asking for them.
func TestSentinez_TenantlessRows(t *testing.T) {
	named := &analyticpb.ListAuditLogsRequest{TenantIds: []string{"tnt_c"}}
	none := &analyticpb.ListAuditLogsRequest{}
	asked := &analyticpb.ListAuditLogsRequest{WithoutTenant: true}

	tests := []struct {
		name     string
		giveUser string
		give     *analyticpb.ListAuditLogsRequest
		wantIds  []string
		wantCode codes.Code
	}{
		{"admin names a tenant", "user_admin", named, []string{"tnt_c"},
			codes.OK},
		{"admin names none", "user_admin", none, nil,
			codes.InvalidArgument},
		{"admin asks for them", "user_admin", asked, nil,
			codes.PermissionDenied},
		{"super admin names none", "user_super", none, nil,
			codes.InvalidArgument},
		{"super admin asks for them", "user_super", asked, []string{""},
			codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := ScopedTenantless(
				asUser(tt.giveUser), withSentinez(), tt.give)

			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, err == nil, ok)
			assert.Equal(t, tt.wantIds, got.GetTenantIds())
		})
	}
}

func TestIsSuperAdmin(t *testing.T) {
	tests := []struct {
		name string
		give string
		want bool
	}{
		{"super admin", "user_super", true},
		{"admin of sentinez", "user_admin", false},
		{"super admin of another tenant", "user_9", false},
		{"in no tenant", "user_8", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := withSentinez().IsSuperAdmin(asUser(tt.give))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestUserIds(t *testing.T) {
	tests := []struct {
		name string
		user string
		give []string
		want Scope
	}{
		{"shares a tenant", "user_1", []string{"user_2", "user_3"},
			Scope{Ids: []string{"user_2"}}},
		{"itself", "user_8", []string{"user_8", "user_1"},
			Scope{Ids: []string{"user_8"}}},
		{"a stranger", "user_8", []string{"user_1"}, Scope{None: true}},
		{"anyone for sentinez", "user_associate", []string{"user_3"},
			Scope{Ids: []string{"user_3"}}},
		{"not for its partners", "user_partner",
			[]string{"user_3", "user_super"},
			Scope{Ids: []string{"user_super"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := withSentinez().UserIds(asUser(tt.user), tt.give)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSentinez_KeepsTheStoredMember(t *testing.T) {
	stored := member("user_9", "tnt_d", _super)

	got := withRolesIn([]*platformpb.Member{stored})

	assert.Empty(t, got[0].GetRoles())
	assert.Equal(t, []typepb.Role{_super}, stored.GetRoles())
}
