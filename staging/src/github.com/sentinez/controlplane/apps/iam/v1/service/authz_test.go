// Copyright 2025 Sentinéz Labs.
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

package iamsvc

import (
	"context"
	"slices"
	"testing"

	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	accountmock "github.com/sentinez/controlplane/apps/iam/v1/repos/accounts/mock"
	usersmock "github.com/sentinez/controlplane/apps/iam/v1/repos/users/mock"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/authz/authztest"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_me       = "user_me"
	_coMember = "user_co"
	_stranger = "user_other"
)

func callerCtx(t *testing.T) context.Context {
	t.Helper()

	return headerstest.User(t.Context(), _me)
}

// tenantMembers answers the member lookups: _me and _coMember are in
// tnt_1, and _stranger in tnt_2.
func tenantMembers(t *testing.T) *membermock.MockIMember {
	t.Helper()

	return membersOf(t, &[]*platformpb.Member{
		{Id: "mem_1", UserId: _me, TenantId: "tnt_1"},
		{Id: "mem_2", UserId: _coMember, TenantId: "tnt_1"},
		{Id: "mem_3", UserId: _stranger, TenantId: "tnt_2"},
	})
}

// membersOf is a repo that lists all, as it is at the time of the call.
func membersOf(t *testing.T, all *[]*platformpb.Member,
) *membermock.MockIMember {
	t.Helper()

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			var found []*platformpb.Member
			for _, m := range *all {
				inTenant := len(req.GetTenantIds()) == 0 ||
					slices.Contains(req.GetTenantIds(), m.GetTenantId())
				isUser := req.GetUserId() == "" ||
					req.GetUserId() == m.GetUserId()
				if inTenant && isUser {
					found = append(found, m)
				}
			}

			return &platformpb.ListMemberResponse{Members: found}, nil
		}).Maybe()

	return repo
}

// serviceOf is a service of the tenants of tenantMembers.
func serviceOf(t *testing.T, users iamrepos.IUser, accounts iamrepos.IAccount,
) *IAMService {
	t.Helper()

	members := tenantMembers(t)

	return New(nil, nil, nil, users, accounts, members,
		authz.New(members, nil))
}

func TestGetUserVisibility(t *testing.T) {
	tests := []struct {
		name     string
		giveCtx  context.Context
		giveId   string
		wantCode codes.Code
	}{
		{"itself", callerCtx(t), _me, codes.OK},
		{"a user of its tenant", callerCtx(t), _coMember, codes.OK},
		{"a user of another tenant", callerCtx(t), _stranger, codes.NotFound},
		{"any user, as a super admin", authztest.SuperAdmin(t), _stranger,
			codes.OK},
		{"nobody signed in", t.Context(), _me, codes.Unauthenticated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := usersmock.NewMockIUser(t)
			users.EXPECT().Get(mock.Anything, tt.giveId).
				Return(&iampb.User{Id: tt.giveId}, nil).Maybe()
			svc := serviceOf(t, users, nil)

			_, err := svc.GetUser(tt.giveCtx,
				&iampb.GetUserRequest{Id: tt.giveId})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// listedUsers makes the user repo record the request it gets.
func listedUsers(
	t *testing.T,
) (*usersmock.MockIUser, *[]*iampb.ListUsersRequest) {
	t.Helper()

	var got []*iampb.ListUsersRequest
	users := usersmock.NewMockIUser(t)
	users.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *iampb.ListUsersRequest,
		) (*iampb.ListUsersResponse, error) {
			got = append(got, req)
			return &iampb.ListUsersResponse{}, nil
		}).Maybe()

	return users, &got
}

func TestListUsersIsScoped(t *testing.T) {
	tests := []struct {
		name      string
		giveCtx   context.Context
		giveReq   *iampb.ListUsersRequest
		wantIds   []string
		wantEmail []string
	}{
		{"no filter lists only itself", callerCtx(t),
			&iampb.ListUsersRequest{}, []string{_me}, nil},
		{"ids keep the users of its tenants", callerCtx(t),
			&iampb.ListUsersRequest{Ids: []string{_coMember, _stranger}},
			[]string{_coMember}, nil},
		{"a lookup by email goes through", callerCtx(t),
			&iampb.ListUsersRequest{Emails: []string{"new@example.com"}},
			nil, []string{"new@example.com"}},
		{"a super admin lists as asked", authztest.SuperAdmin(t),
			&iampb.ListUsersRequest{}, nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users, got := listedUsers(t)
			svc := serviceOf(t, users, nil)

			_, err := svc.ListUsers(tt.giveCtx, tt.giveReq)

			require.NoError(t, err)
			require.Len(t, *got, 1)
			assert.Equal(t, tt.wantIds, (*got)[0].GetIds())
			assert.Equal(t, tt.wantEmail, (*got)[0].GetEmails())
		})
	}
}

func TestListUsersOfOthersRunsNoQuery(t *testing.T) {
	users, got := listedUsers(t)
	svc := serviceOf(t, users, nil)

	resp, err := svc.ListUsers(callerCtx(t),
		&iampb.ListUsersRequest{Ids: []string{_stranger}})

	require.NoError(t, err)
	assert.Empty(t, resp.GetUsers())
	assert.Empty(t, *got, "an empty filter would list every user")
}

func TestListUsersLooksUpFewEmails(t *testing.T) {
	users, _ := listedUsers(t)
	svc := serviceOf(t, users, nil)

	_, err := svc.ListUsers(callerCtx(t), &iampb.ListUsersRequest{
		Emails: []string{"a@x.io", "b@x.io", "c@x.io", "d@x.io", "e@x.io",
			"f@x.io"},
	})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestListAccounts(t *testing.T) {
	tests := []struct {
		name        string
		giveCtx     context.Context
		giveUserIds []string
		wantUserIds []string
		wantListed  bool
	}{
		{"no filter lists its own", callerCtx(t), nil, []string{_me}, true},
		{"its own id", callerCtx(t), []string{_me}, []string{_me}, true},
		{"the accounts of others", callerCtx(t), []string{_stranger}, nil,
			false},
		{"a super admin", authztest.SuperAdmin(t), []string{_stranger},
			[]string{_stranger}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got *iampb.ListAccountsRequest
			accounts := accountmock.NewMockIAccount(t)
			accounts.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
				func(_ context.Context, req *iampb.ListAccountsRequest,
				) (*iampb.ListAccountsResponse, error) {
					got = req
					return &iampb.ListAccountsResponse{}, nil
				}).Maybe()
			svc := serviceOf(t, nil, accounts)

			_, err := svc.ListAccounts(tt.giveCtx,
				&iampb.ListAccountsRequest{UserIds: tt.giveUserIds})

			require.NoError(t, err)
			assert.Equal(t, tt.wantListed, got != nil)
			assert.Equal(t, tt.wantUserIds, got.GetUserIds())
		})
	}
}

func TestDeleteUserWithoutId(t *testing.T) {
	svc := serviceOf(t, nil, nil)

	_, err := svc.DeleteUser(authztest.SuperAdmin(t),
		&iampb.DeleteUserRequest{})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestDeleteUserLeavesItsTenants(t *testing.T) {
	tx := &dbxtest.Recorder{}
	inTx := mock.MatchedBy(dbxtest.InTx)
	members := tenantMembers(t)
	members.EXPECT().Delete(inTx, "mem_2").Return(nil).Once()
	accounts := accountmock.NewMockIAccount(t)
	accounts.EXPECT().DeleteByUserId(inTx, _coMember).Return(nil)
	users := usersmock.NewMockIUser(t)
	users.EXPECT().Delete(inTx, _coMember).Return(nil)
	svc := New(nil, tx, nil, users, accounts, members,
		authz.New(members, nil))

	_, err := svc.DeleteUser(authztest.SuperAdmin(t),
		&iampb.DeleteUserRequest{Id: _coMember})

	require.NoError(t, err)
	assert.Equal(t, 1, tx.Committed)
}

// the username is the email of an account created without one, and both
// rows are written in one transaction.
func TestCreateUserAccountUsername(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"given", "me", "me"},
		{"the email", "", "me@example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &dbxtest.Recorder{}
			inTx := mock.MatchedBy(dbxtest.InTx)
			users := usersmock.NewMockIUser(t)
			users.EXPECT().Create(inTx, mock.Anything).
				Return(&iampb.User{Id: _me}, nil)
			accounts := accountmock.NewMockIAccount(t)
			accounts.EXPECT().Create(inTx, mock.Anything).RunAndReturn(
				func(_ context.Context,
					acc *iamrepos.AccountX) (*iamrepos.AccountX, error) {
					return acc, nil
				})
			svc := New(nil, tx, nil, users, accounts, nil, nil)

			got, err := svc.createUserAccount(t.Context(), &iampb.User{},
				&iamrepos.AccountX{Account: &iampb.Account{
					Username: tt.give, Email: "me@example.com"}})

			require.NoError(t, err)
			assert.Equal(t, tt.want, got.GetUsername())
			assert.Equal(t, _me, got.GetUserId())
			assert.Equal(t, 1, tx.Committed)
		})
	}
}
