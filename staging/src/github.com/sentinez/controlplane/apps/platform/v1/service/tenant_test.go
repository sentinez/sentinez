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
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/sentinez/common/szconfig"
	"github.com/sentinez/common/szerror"
	sztoken "github.com/sentinez/common/szsecurity/token"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	tenantmock "github.com/sentinez/controlplane/apps/platform/v1/repos/tenants/mock"
	"github.com/sentinez/controlplane/pkg/authz/authztest"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _createTenantReq = &platformpb.CreateTenantRequest{
	Name:        "acme",
	Description: "acme team",
	Plan:        typepb.Plan_PLAN_FREE,
}

// authContext returns a context carrying a bearer token of userId.
func authContext(t *testing.T, userId string) context.Context {
	t.Helper()

	secret := base64.StdEncoding.EncodeToString([]byte("congchualunglinh"))
	szconfig.SetEnv(settingpb.Sz_SZ_SECRET_KEY, secret)

	token, err := sztoken.TokenGenerator(&typepb.Context{
		UserId:   userId,
		ExpireAt: timestamppb.New(time.Now().Add(time.Hour)),
	})
	require.NoError(t, err)

	md := metadata.Pairs(headers.AuthHeader, "Bearer "+token)
	return metadata.NewIncomingContext(t.Context(), md)
}

// asAdmin returns the context of a super admin, in every tenant.
func asAdmin(t *testing.T) context.Context {
	t.Helper()

	return authztest.SuperAdmin(t)
}

// asUser returns a context of userId signed in.
func asUser(t *testing.T, userId string) context.Context {
	t.Helper()

	return headerstest.User(t.Context(), userId)
}

// _inTx matches the context of a transaction.
var _inTx = mock.MatchedBy(dbxtest.InTx)

// tenantRepo expects the tenant of _createTenantReq to be created.
func tenantRepo(t *testing.T) *tenantmock.MockITenant {
	t.Helper()

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Create(_inTx, mock.Anything).RunAndReturn(
		func(_ context.Context,
			tenant *platformpb.Tenant) (*platformpb.Tenant, error) {
			tenant.Id = _tenantId
			return tenant, nil
		})

	return repo
}

func TestCreateTenant(t *testing.T) {
	tx := &dbxtest.Recorder{}

	members := membermock.NewMockIMember(t)
	members.EXPECT().Create(_inTx, &platformpb.Member{
		UserId:   _userId,
		TenantId: _tenantId,
		Roles:    []typepb.Role{typepb.Role_ROLE_ADMIN},
	}).Return(&platformpb.Member{}, nil)

	resp, err := New(tx, nil, members, tenantRepo(t), nil).
		CreateTenant(authContext(t, _userId), _createTenantReq)

	require.NoError(t, err)
	assert.Equal(t, _tenantId, resp.GetTenant().GetId())
	assert.Equal(t, "acme", resp.GetTenant().GetName())
	assert.Equal(t, 1, tx.Committed)
}

func TestCreateTenantRollsBackWhenMemberFails(t *testing.T) {
	tx := &dbxtest.Recorder{}

	members := membermock.NewMockIMember(t)
	members.EXPECT().Create(_inTx, mock.Anything).
		Return(nil, errors.New("insert member"))

	_, err := New(tx, nil, members, tenantRepo(t), nil).
		CreateTenant(authContext(t, _userId), _createTenantReq)

	require.Error(t, err)
	assert.Equal(t, 1, tx.RolledBack)
}

func TestCreateTenantWithoutToken(t *testing.T) {
	_, err := New(nil, nil, nil, nil, nil).
		CreateTenant(t.Context(), _createTenantReq)

	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestGetTenant(t *testing.T) {
	want := &platformpb.Tenant{Id: _tenantId}

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).Return(want, nil)

	resp, err := New(nil, nil, nil, repo, nil).GetTenant(asAdmin(t),
		&platformpb.GetTenantRequest{Id: _tenantId})

	require.NoError(t, err)
	assert.Equal(t, want, resp.GetTenant())
}

// missingTenant returns a service whose tenant repo has no rows.
func missingTenant(t *testing.T) *Service {
	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).Return(nil, szerror.ErrNotFound)

	return New(nil, nil, nil, repo, nil)
}

func TestGetTenantNotFound(t *testing.T) {
	_, err := missingTenant(t).GetTenant(asAdmin(t),
		&platformpb.GetTenantRequest{Id: _tenantId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateTenantNotFound(t *testing.T) {
	_, err := missingTenant(t).UpdateTenant(asAdmin(t),
		&platformpb.UpdateTenantRequest{Id: _tenantId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestDeleteTenantNotFound(t *testing.T) {
	_, err := missingTenant(t).DeleteTenant(asAdmin(t),
		&platformpb.DeleteTenantRequest{Id: _tenantId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateTenant(t *testing.T) {
	want := &platformpb.Tenant{
		Id: _tenantId, Name: "acme", Plan: typepb.Plan_PLAN_PRO,
	}

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).
		Return(&platformpb.Tenant{Id: _tenantId}, nil)
	repo.EXPECT().Update(mock.Anything, want,
		[]string{platformpb.Tenant_Name, platformpb.Tenant_Plan}).Return(nil)

	// no mask: the fields set in tenant
	_, err := New(nil, nil, nil, repo, nil).UpdateTenant(asAdmin(t),
		&platformpb.UpdateTenantRequest{
			Id: _tenantId,
			Tenant: &platformpb.Tenant{
				Name: "acme", Plan: typepb.Plan_PLAN_PRO,
			},
		})

	require.NoError(t, err)
}

func TestUpdateTenantMaskClears(t *testing.T) {
	want := &platformpb.Tenant{
		Id: _tenantId, Name: "acme", Plan: typepb.Plan_PLAN_FREE,
	}

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).
		Return(&platformpb.Tenant{
			Id: _tenantId, Description: "old", Plan: typepb.Plan_PLAN_FREE,
		}, nil)
	repo.EXPECT().Update(mock.Anything, want, []string{
		platformpb.Tenant_Description, platformpb.Tenant_Name,
	}).Return(nil)

	_, err := New(nil, nil, nil, repo, nil).UpdateTenant(asAdmin(t),
		&platformpb.UpdateTenantRequest{
			Id:         _tenantId,
			Tenant:     &platformpb.Tenant{Name: "acme"},
			UpdateMask: maskOf(platformpb.Tenant_Name, "description"),
		})

	require.NoError(t, err)
}

func TestUpdateTenantInvalidMask(t *testing.T) {
	tests := []struct {
		name      string
		givePaths []string
	}{
		{"field not updatable", []string{platformpb.Tenant_Id}},
		{"plan cleared", []string{platformpb.Tenant_Plan}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := tenantmock.NewMockITenant(t)
			repo.EXPECT().Get(mock.Anything, _tenantId).
				Return(&platformpb.Tenant{
					Id: _tenantId, Plan: typepb.Plan_PLAN_FREE,
				}, nil)

			_, err := New(nil, nil, nil, repo, nil).UpdateTenant(
				asAdmin(t), &platformpb.UpdateTenantRequest{
					Id:         _tenantId,
					Tenant:     &platformpb.Tenant{Id: "tnt_other"},
					UpdateMask: maskOf(tt.givePaths...),
				})

			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

func TestDeleteTenant(t *testing.T) {
	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).
		Return(&platformpb.Tenant{Id: _tenantId}, nil)
	repo.EXPECT().Delete(mock.Anything, _tenantId).Return(nil)

	_, err := New(nil, nil, nil, repo, nil).DeleteTenant(asAdmin(t),
		&platformpb.DeleteTenantRequest{Id: _tenantId})

	require.NoError(t, err)
}

func TestListTenant(t *testing.T) {
	req := &platformpb.ListTenantRequest{Plan: typepb.Plan_PLAN_FREE}
	want := &platformpb.ListTenantResponse{
		Tenants: []*platformpb.Tenant{{Id: _tenantId}},
	}

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().List(mock.Anything, req).Return(want, nil)

	resp, err := New(nil, nil, nil, repo, nil).ListTenant(asAdmin(t), req)

	require.NoError(t, err)
	assert.Equal(t, want, resp)
}
