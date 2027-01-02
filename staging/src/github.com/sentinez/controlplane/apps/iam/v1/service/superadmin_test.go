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

package iamsvc

import (
	"context"
	"slices"
	"testing"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	accountmock "github.com/sentinez/controlplane/apps/iam/v1/repos/accounts/mock"
	usersmock "github.com/sentinez/controlplane/apps/iam/v1/repos/users/mock"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/authz/authztest"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_rootName = "root"
	_rootMail = "root@example.com"
	_rootPass = "correct horse"

	_asSuper     = typepb.Role_ROLE_SUPER_ADMIN
	_asAssociate = typepb.Role_ROLE_ASSOCIATE
)

// platform is the accounts of root and the members of the tenant that runs
// the platform, as the repos store them.
type platform struct {
	svc     *IAMService
	tx      *dbxtest.Recorder
	account *iampb.Account
	members []*platformpb.Member
}

type platformOpts struct {
	// password the one of the account of root, none without it.
	password string
	members  []*platformpb.Member
	unset    bool
}

func newPlatform(t *testing.T, opts platformOpts) *platform {
	t.Helper()

	p := &platform{tx: &dbxtest.Recorder{}, members: opts.members}
	if opts.password != "" {
		hash, err := hashPassword(opts.password)
		require.NoError(t, err)
		p.account = &iampb.Account{Id: "acct_1", UserId: _me,
			Username: _rootName, PasswordHash: hash}
	}

	conf := &settingpb.Config{}
	if !opts.unset {
		conf.Env = map[string]string{
			settingpb.Sz_SZ_ADMIN_USERNAME.String(): _rootName,
			settingpb.Sz_SZ_ADMIN_EMAIL.String():    _rootMail,
			settingpb.Sz_SZ_ADMIN_PASSWORD.String(): _rootPass,
		}
	}

	members := p.memberRepo(t)
	p.svc = New(conf, p.tx, nil, p.userRepo(t), p.accountRepo(t), members,
		authz.New(members, nil))

	return p
}

func (p *platform) userRepo(t *testing.T) iamrepos.IUser {
	t.Helper()

	repo := usersmock.NewMockIUser(t)
	repo.EXPECT().GetByEmail(mock.Anything, _rootMail).
		Return(nil, szerror.ErrNotFound).Maybe()
	repo.EXPECT().Create(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, user *iampb.User) (*iampb.User, error) {
			user.Id = _me
			return user, nil
		}).Maybe()

	return repo
}

func (p *platform) accountRepo(t *testing.T) iamrepos.IAccount {
	t.Helper()

	repo := accountmock.NewMockIAccount(t)
	repo.EXPECT().GetByProvider(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ iampb.Provider, name string,
		) (*iamrepos.AccountX, error) {
			if p.account == nil || p.account.GetUsername() != name {
				return nil, szerror.ErrNotFound
			}

			return &iamrepos.AccountX{Account: p.account}, nil
		}).Maybe()
	repo.EXPECT().Create(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, acc *iamrepos.AccountX,
		) (*iamrepos.AccountX, error) {
			p.account = acc.Account
			return acc, nil
		}).Maybe()
	repo.EXPECT().Update(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, acc *iamrepos.AccountX) error {
			p.account.PasswordHash = acc.GetPasswordHash()
			return nil
		}).Maybe()

	return repo
}

func (p *platform) memberRepo(t *testing.T) *membermock.MockIMember {
	t.Helper()

	repo := membersOf(t, &p.members)
	repo.EXPECT().Create(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, m *platformpb.Member,
		) (*platformpb.Member, error) {
			p.members = append(p.members, m)
			return m, nil
		}).Maybe()
	repo.EXPECT().Update(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, m *platformpb.Member) error {
			for _, stored := range p.members {
				if stored.GetId() == m.GetId() {
					stored.Roles = m.GetRoles()
				}
			}

			return nil
		}).Maybe()

	return repo
}

// superAdmins are the users who are super admins.
func (p *platform) superAdmins() []string {
	var ids []string
	for _, m := range p.members {
		if slices.Contains(m.GetRoles(), _asSuper) &&
			m.GetTenantId() == authz.SentinezTenantId {
			ids = append(ids, m.GetUserId())
		}
	}

	return ids
}

func TestEnsureSuperAdmin(t *testing.T) {
	tests := []struct {
		name       string
		give       platformOpts
		wantErr    error
		wantSupers []string
		wantTx     int
	}{
		{name: "none yet", wantSupers: []string{_me}, wantTx: 1},
		{name: "the account exists", give: platformOpts{password: _rootPass},
			wantSupers: []string{_me}, wantTx: 1},
		{name: "a member already", give: platformOpts{password: _rootPass,
			members: []*platformpb.Member{
				authztest.SentinezMember("mem_1", _me, _asAssociate)}},
			wantSupers: []string{_me}, wantTx: 1},
		{name: "somebody else has the name",
			give:    platformOpts{password: "another one"},
			wantErr: errAdminTaken},
		{name: "one exists", give: platformOpts{
			members: []*platformpb.Member{
				authztest.SentinezMember("mem_2", _stranger, _asSuper)}},
			wantSupers: []string{_stranger}},
		{name: "not set", give: platformOpts{unset: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPlatform(t, tt.give)

			err := p.svc.EnsureSuperAdmin(t.Context())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantSupers, p.superAdmins())
			assert.Equal(t, tt.wantTx, p.tx.Committed)
		})
	}
}

// the user made at startup signs in as any other one.
func TestEnsureSuperAdminSignsIn(t *testing.T) {
	p := newPlatform(t, platformOpts{})
	require.NoError(t, p.svc.EnsureSuperAdmin(t.Context()))

	assert.Equal(t, _rootName, p.account.GetUsername())
	assert.Equal(t, _rootMail, p.account.GetEmail())
	assert.True(t, checkPasswordHash(_rootPass, p.account.GetPasswordHash()))
}

var _resetCases = []struct {
	name       string
	give       platformOpts
	wantErr    error
	wantSupers []string
}{
	{name: "password forgotten", give: platformOpts{
		password: "forgotten one", members: []*platformpb.Member{
			authztest.SentinezMember("mem_1", _me, _asSuper)}},
		wantSupers: []string{_me}},
	{name: "role and password lost", give: platformOpts{
		password: "forgotten one", members: []*platformpb.Member{
			authztest.SentinezMember("mem_1", _me, _asAssociate)}},
		wantSupers: []string{_me}},
	{name: "beside another one", give: platformOpts{
		members: []*platformpb.Member{
			authztest.SentinezMember("mem_2", _stranger, _asSuper)}},
		wantSupers: []string{_stranger, _me}},
	{name: "the account of somebody else",
		give:    platformOpts{password: "another one"},
		wantErr: errAdminTaken},
	{name: "not set", give: platformOpts{unset: true},
		wantErr: errAdminUnset},
}

func TestResetSuperAdmin(t *testing.T) {
	for _, tt := range _resetCases {
		t.Run(tt.name, func(t *testing.T) {
			p := newPlatform(t, tt.give)

			err := p.svc.ResetSuperAdmin(t.Context())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantSupers, p.superAdmins())
			if tt.wantErr == nil {
				assert.True(t, checkPasswordHash(
					_rootPass, p.account.GetPasswordHash()))
			}
		})
	}
}

func TestLastSuperAdminIsNotDeleted(t *testing.T) {
	p := newPlatform(t, platformOpts{members: []*platformpb.Member{
		authztest.SentinezMember("mem_1", _me, _asSuper),
		authztest.SentinezMember("mem_2", _coMember, _asAssociate),
	}})

	_, err := p.svc.DeleteUser(authztest.SuperAdmin(t),
		&iampb.DeleteUserRequest{Id: _me})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Equal(t, []string{_me}, p.superAdmins())
}
