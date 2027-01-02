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
	"github.com/sentinez/controlplane/pkg/authz/authztest"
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

// TestSuperAdminOnlyInSentinez: not even a super admin makes one in another
// tenant.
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

// _self is the super admin user_1.
var _self = authztest.SentinezMember("mem_1", "user_1", _super)

var _sentinezMemberCases = []struct {
	name       string
	giveUser   string
	giveTarget *platformpb.Member
	giveOthers []*platformpb.Member
	wantCode   codes.Code
}{
	{"super admin, an admin", "user_1",
		authztest.SentinezMember("mem_2", "user_2", _admin),
		[]*platformpb.Member{_self}, codes.OK},
	{"super admin, another one", "user_1",
		authztest.SentinezMember("mem_2", "user_2", _super),
		[]*platformpb.Member{_self}, codes.OK},
	{"the last super admin", "user_1", _self,
		[]*platformpb.Member{
			authztest.SentinezMember("mem_2", "user_2", _admin)},
		codes.PermissionDenied},
	{"admin", "user_2", _self, []*platformpb.Member{
		authztest.SentinezMember("mem_2", "user_2", _admin),
		authztest.SentinezMember("mem_3", "user_3", _super)},
		codes.PermissionDenied},
}

// TestSentinezMembers: the super admins alone change them, and one stays.
func TestSentinezMembers(t *testing.T) {
	for _, tt := range _sentinezMemberCases {
		t.Run(tt.name, func(t *testing.T) {
			ctx := asUser(t, tt.giveUser)
			svc := New(nil, nil,
				memberOf(t, tt.giveTarget, tt.giveOthers...), nil, nil)

			_, err := svc.UpdateMember(authz.WithMethod(ctx,
				platformpb.GetPlatformServiceUpdateMember()),
				&platformpb.UpdateMemberRequest{Id: tt.giveTarget.GetId(),
					Roles: roleOf(typepb.Role_ROLE_ASSOCIATE)})
			assert.Equal(t, tt.wantCode, status.Code(err), "demoted")

			_, err = svc.DeleteMember(authz.WithMethod(ctx,
				platformpb.GetPlatformServiceDeleteMember()),
				&platformpb.DeleteMemberRequest{Id: tt.giveTarget.GetId()})
			assert.Equal(t, tt.wantCode, status.Code(err), "removed")
		})
	}
}
