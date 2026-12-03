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

package consolesvc

import (
	"testing"

	membermock "github.com/sentinez/controlplane/apps/console/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/pkg/szerror"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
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
	want := &consolepb.Member{
		UserId: _userId, TenantId: _tenantId, Roles: roles,
	}

	repo := membermock.NewMockIMember(t)
	// only this user in this tenant: other members must not block the invite
	repo.EXPECT().List(mock.Anything, &consolepb.ListMemberRequest{
		TenantIds: []string{_tenantId}, UserId: _userId,
	}).Return(&consolepb.ListMemberResponse{}, nil)
	repo.EXPECT().Create(mock.Anything, want).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).CreateMember(asAdmin(t),
		&consolepb.CreateMemberRequest{
			UserId: _userId, TenantId: _tenantId, Roles: roles,
		})

	require.NoError(t, err)
	assert.Equal(t, want, resp.GetMember())
}

func TestCreateMemberAlreadyExists(t *testing.T) {
	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, mock.Anything).Return(
		&consolepb.ListMemberResponse{
			Members: []*consolepb.Member{{Id: _memberId, UserId: _userId}},
		}, nil)

	_, err := New(nil, nil, repo, nil, nil).CreateMember(asAdmin(t),
		&consolepb.CreateMemberRequest{UserId: _userId, TenantId: _tenantId})

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestGetMember(t *testing.T) {
	want := &consolepb.Member{Id: _memberId}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).GetMember(asAdmin(t),
		&consolepb.GetMemberRequest{Id: _memberId})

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
		&consolepb.GetMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateMemberNotFound(t *testing.T) {
	_, err := missingMember(t).UpdateMember(asAdmin(t),
		&consolepb.UpdateMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestDeleteMemberNotFound(t *testing.T) {
	_, err := missingMember(t).DeleteMember(asAdmin(t),
		&consolepb.DeleteMemberRequest{Id: _memberId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateMember(t *testing.T) {
	roles := []typepb.Role{typepb.Role_ROLE_ADMIN}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).
		Return(&consolepb.Member{Id: _memberId}, nil)
	repo.EXPECT().Update(mock.Anything,
		&consolepb.Member{Id: _memberId, Roles: roles}).Return(nil)

	ctx, change := auditchange.With(asAdmin(t))

	_, err := New(nil, nil, repo, nil, nil).UpdateMember(ctx,
		&consolepb.UpdateMemberRequest{Id: _memberId, Roles: roles})

	require.NoError(t, err)
	before, after, paths := change.Get()
	assert.Empty(t, before.(*consolepb.Member).GetRoles())
	assert.Equal(t, roles, after.(*consolepb.Member).GetRoles())
	assert.Equal(t, []string{consolepb.Member_Roles}, paths)
}

func TestDeleteMember(t *testing.T) {
	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).
		Return(&consolepb.Member{Id: _memberId}, nil)
	repo.EXPECT().Delete(mock.Anything, _memberId).Return(nil)

	_, err := New(nil, nil, repo, nil, nil).DeleteMember(asAdmin(t),
		&consolepb.DeleteMemberRequest{Id: _memberId})

	require.NoError(t, err)
}

func TestListMember(t *testing.T) {
	req := &consolepb.ListMemberRequest{TenantIds: []string{_tenantId}}
	want := &consolepb.ListMemberResponse{
		Members: []*consolepb.Member{{Id: _memberId}},
	}

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, req).Return(want, nil)

	resp, err := New(nil, nil, repo, nil, nil).ListMember(asAdmin(t), req)

	require.NoError(t, err)
	assert.Equal(t, want, resp)
}
