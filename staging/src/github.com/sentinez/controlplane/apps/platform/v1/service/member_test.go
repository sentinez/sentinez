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
	"testing"

	"github.com/sentinez/common/szerror"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/auditchange"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_memberId = "mem_1"
	_userId   = "user_1"
	_tenantId = "tnt_1"
)

func TestCreateMember(t *testing.T) {
	roles := []typepb.Role{typepb.Role_ROLE_MEMBER}
	want := &platformpb.Member{
		UserId: _userId, TenantId: _tenantId, Roles: roles,
	}

	repo := membermock.NewMockIMember(t)
	// only this user in this tenant: other members must not block the invite
	repo.EXPECT().List(mock.Anything, &platformpb.ListMemberRequest{
		TenantIds: []string{_tenantId}, UserId: _userId,
	}).Return(&platformpb.ListMemberResponse{}, nil)
	repo.EXPECT().Create(mock.Anything, want).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).CreateMember(asAdmin(t),
		&platformpb.CreateMemberRequest{
			UserId: _userId, TenantId: _tenantId, Roles: roles,
		})

	require.NoError(t, err)
	assert.Equal(t, want, resp.GetMember())
}

func TestCreateMemberAlreadyExists(t *testing.T) {
	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, mock.Anything).Return(
		&platformpb.ListMemberResponse{
			Members: []*platformpb.Member{{Id: _memberId, UserId: _userId}},
		}, nil)

	_, err := New(nil, nil, repo, nil, nil).CreateMember(asAdmin(t),
		&platformpb.CreateMemberRequest{UserId: _userId, TenantId: _tenantId})

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestGetMember(t *testing.T) {
	want := &platformpb.Member{Id: _memberId}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).GetMember(asAdmin(t),
		&platformpb.GetMemberRequest{Id: _memberId})

	require.NoError(t, err)
	assert.Equal(t, want, resp.GetMember())
}

// missingMember returns a service whose member repo has no rows.
func missingMember(t *testing.T) *Service {
	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).Return(nil, szerror.ErrNotFound)

	return New(nil, nil, repo, nil, nil)
}

func TestGetMemberNotFound(t *testing.T) {
	_, err := missingMember(t).GetMember(asAdmin(t),
		&platformpb.GetMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateMemberNotFound(t *testing.T) {
	_, err := missingMember(t).UpdateMember(asAdmin(t),
		&platformpb.UpdateMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestDeleteMemberNotFound(t *testing.T) {
	_, err := missingMember(t).DeleteMember(asAdmin(t),
		&platformpb.DeleteMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateMember(t *testing.T) {
	roles := []typepb.Role{typepb.Role_ROLE_ADMIN}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).
		Return(&platformpb.Member{Id: _memberId}, nil)
	repo.EXPECT().Update(mock.Anything,
		&platformpb.Member{Id: _memberId, Roles: roles}).Return(nil)

	ctx, change := auditchange.With(asAdmin(t))

	_, err := New(nil, nil, repo, nil, nil).UpdateMember(ctx,
		&platformpb.UpdateMemberRequest{Id: _memberId, Roles: roles})

	require.NoError(t, err)
	before, after, paths := change.Get()
	assert.Empty(t, before.(*platformpb.Member).GetRoles())
	assert.Equal(t, roles, after.(*platformpb.Member).GetRoles())
	assert.Equal(t, []string{
		platformpb.Member_Roles, platformpb.Member_PartnerAccess}, paths)
}

func TestDeleteMember(t *testing.T) {
	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).
		Return(&platformpb.Member{Id: _memberId}, nil)
	repo.EXPECT().Delete(mock.Anything, _memberId).Return(nil)

	_, err := New(nil, nil, repo, nil, nil).DeleteMember(asAdmin(t),
		&platformpb.DeleteMemberRequest{Id: _memberId})

	require.NoError(t, err)
}

func TestListMember(t *testing.T) {
	req := &platformpb.ListMemberRequest{TenantIds: []string{_tenantId}}
	want := &platformpb.ListMemberResponse{
		Members: []*platformpb.Member{{Id: _memberId}},
	}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, req).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).ListMember(asAdmin(t), req)

	require.NoError(t, err)
	assert.Equal(t, want, resp)
}
