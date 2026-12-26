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

	"github.com/sentinez/controlplane/pkg/auditowner"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// partnerOf is the partner user_p of tnt_a, with permissions on the
// resources.
func partnerOf(permissions ...typepb.Permission) *platformpb.Member {
	m := member("user_p", "tnt_a", _partner)
	m.PartnerAccess = &typepb.PartnerAccess{Grants: []*typepb.FeatureGrant{{
		Feature:     typepb.Feature_FEATURE_PLAT_RESOURCE,
		Permissions: permissions,
	}}}

	return m
}

func TestRequireAny(t *testing.T) {
	tests := []struct {
		name       string
		giveUser   string
		giveMethod *typepb.XMethod
		wantCode   codes.Code
	}{
		{"leader of one tenant writes", "user_1", _write, codes.OK},
		{"leader manages nothing", "user_1", _manage,
			codes.PermissionDenied},
		{"no tenant reads", "user_8", _read, codes.OK},
		{"no tenant writes", "user_8", _write, codes.PermissionDenied},
		{"undeclared method", "user_1", nil, codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, _ := newAuthorizer()

			_, err := az.RequireAny(asUser(tt.giveUser), tt.giveMethod)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestRequireAny_Partner(t *testing.T) {
	const (
		read  = typepb.Permission_PERMISSION_READ
		write = typepb.Permission_PERMISSION_WRITE
	)
	tests := []struct {
		name       string
		give       []typepb.Permission
		giveMethod *typepb.XMethod
		wantCode   codes.Code
	}{
		{"nothing by default", nil, _read, codes.PermissionDenied},
		{"reads", []typepb.Permission{read}, _read, codes.OK},
		{"reads only", []typepb.Permission{read}, _write,
			codes.PermissionDenied},
		{"writes", []typepb.Permission{read, write}, _write, codes.OK},
		{"never manages", []typepb.Permission{read, write}, _manage,
			codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, members := newAuthorizer()
			members.members = append(members.members, partnerOf(tt.give...))

			_, err := az.RequireAny(asUser("user_p"), tt.giveMethod)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// TestRequireAny_KeepsTheMemberships: the checks of the call do not read
// them again, and still tell the tenants apart.
func TestRequireAny_KeepsTheMemberships(t *testing.T) {
	az, members := newAuthorizer()

	ctx, err := az.RequireAny(asUser("user_1"), _write)
	require.NoError(t, err)

	require.NoError(t, az.RequireTenant(ctx, "tnt_a"))
	assert.Equal(t, codes.PermissionDenied,
		status.Code(az.RequireTenant(ctx, "tnt_b")))
	assert.Equal(t, codes.NotFound,
		status.Code(az.RequireTenant(ctx, "tnt_c")))
	assert.Equal(t, 1, members.calls)
}

// TestRequireAny_MembershipsOfTheCaller: another caller on the context does
// not act through the memberships kept for the first one.
func TestRequireAny_MembershipsOfTheCaller(t *testing.T) {
	az, _ := newAuthorizer()

	ctx, err := az.RequireAny(asUser("user_1"), _write)
	require.NoError(t, err)

	err = az.RequireTenant(headerstest.User(ctx, "user_3"), "tnt_a")
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestRequireAny_DeniedRecordsTheOnlyTenant(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"one tenant", "user_4", "tnt_a"},
		{"two tenants", "user_1", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			az, members := newAuthorizer()
			members.members = append(members.members,
				member("user_4", "tnt_a", _associate))
			ctx, owner := auditowner.With(asUser(tt.give))

			_, err := az.RequireAny(ctx, _manage)

			require.Error(t, err)
			tenantId, _ := owner.Ids()
			assert.Equal(t, tt.want, tenantId)
		})
	}
}

func TestTenantIds_OnlyWhereGranted(t *testing.T) {
	az, _ := newAuthorizer()

	scope, err := az.TenantIds(WithMethod(asUser("user_1"), _write), nil)

	require.NoError(t, err)
	assert.Equal(t, Scope{Ids: []string{"tnt_a"}}, scope)
}

func TestRequireTenantRole(t *testing.T) {
	az, _ := newAuthorizer()
	ctx := WithMethod(asUser("user_2"), _manage)

	require.NoError(t, az.RequireTenantRole(ctx, "tnt_a", Manage))
	assert.Equal(t, codes.PermissionDenied,
		status.Code(az.RequireTenantRole(ctx, "tnt_a", Billing)))
	assert.Equal(t, codes.NotFound,
		status.Code(az.RequireTenantRole(ctx, "tnt_c", Manage)))
}

func TestNoMethodDeniesUsers(t *testing.T) {
	az, _ := newAuthorizer()
	ctx := headerstest.User(context.Background(), "user_2")

	assert.Equal(t, codes.PermissionDenied,
		status.Code(az.RequireTenant(ctx, "tnt_a")))
}
