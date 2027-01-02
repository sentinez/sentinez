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
	"testing"

	"github.com/sentinez/common/szerror"
	tenantmock "github.com/sentinez/controlplane/apps/platform/v1/repos/tenants/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEnsureSentinezTenant(t *testing.T) {
	tests := []struct {
		name       string
		giveErr    error
		wantCreate bool
	}{
		{"missing", szerror.ErrNotFound, true},
		{"kept as it is", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenants := tenantmock.NewMockITenant(t)
			tenants.EXPECT().Get(mock.Anything, authz.SentinezTenantId).
				Return(&platformpb.Tenant{}, tt.giveErr)
			if tt.wantCreate {
				tenants.EXPECT().Upsert(mock.Anything, mock.MatchedBy(
					func(tenant *platformpb.Tenant) bool {
						return tenant.GetId() == authz.SentinezTenantId
					})).Return(nil)
			}

			err := New(nil, nil, nil, tenants, nil).
				EnsureSentinezTenant(t.Context())

			require.NoError(t, err)
		})
	}
}

func TestEnsureSentinezTenantFails(t *testing.T) {
	tenants := tenantmock.NewMockITenant(t)
	tenants.EXPECT().Get(mock.Anything, mock.Anything).
		Return(nil, context.DeadlineExceeded)

	err := New(nil, nil, nil, tenants, nil).EnsureSentinezTenant(t.Context())

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestSentinezTenantIsNotDeleted(t *testing.T) {
	svc := New(nil, nil, nil, tenantmock.NewMockITenant(t), nil)

	_, err := svc.DeleteTenant(asAdmin(t),
		&platformpb.DeleteTenantRequest{Id: authz.SentinezTenantId})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// TestSuperAdminOnlyInSentinez: not even the admin site makes one in
// another tenant.
func TestSuperAdminOnlyInSentinez(t *testing.T) {
	target := adminMember("mem_1", "user_1")
	svc := New(nil, nil, memberOf(t, target), nil, nil)
	super := roleOf(typepb.Role_ROLE_SUPER_ADMIN)

	_, err := svc.CreateMember(asAdmin(t), &platformpb.CreateMemberRequest{
		UserId: "user_2", TenantId: _tenantId, Roles: super})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = svc.UpdateMember(asAdmin(t), &platformpb.UpdateMemberRequest{
		Id: "mem_1", Roles: super})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// TestSentinezMembers: the admin site alone changes them, the last admin
// included.
func TestSentinezMembers(t *testing.T) {
	remove := platformpb.GetPlatformServiceDeleteMember()
	tests := []struct {
		name     string
		giveCtx  context.Context
		wantCode codes.Code
	}{
		{"super admin", authz.WithMethod(asUser(t, "user_1"), remove),
			codes.PermissionDenied},
		{"admin site", asAdmin(t), codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			self := &platformpb.Member{
				Id: "mem_1", UserId: "user_1",
				TenantId: authz.SentinezTenantId,
				Roles:    roleOf(typepb.Role_ROLE_SUPER_ADMIN),
			}

			_, err := New(nil, nil, memberOf(t, self), nil, nil).
				DeleteMember(tt.giveCtx,
					&platformpb.DeleteMemberRequest{Id: "mem_1"})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}
