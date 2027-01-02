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
	"errors"
	"fmt"

	"github.com/sentinez/common/szlog"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var (
	errAdminUnset = errors.New("set SZ_ADMIN_USERNAME, SZ_ADMIN_EMAIL " +
		"and SZ_ADMIN_PASSWORD")
	errAdminTaken = errors.New("the account of SZ_ADMIN_USERNAME or " +
		"SZ_ADMIN_EMAIL exists with another password")
)

// adminOf returns the sign-up of the super admin of the settings, false when
// one of them is not set.
func (srv *IAMService) adminOf() (*iampb.CreateAccountRequest, bool) {
	username := srv.config.Get(settingpb.Sz_SZ_ADMIN_USERNAME)
	a := &iampb.CreateAccountRequest{
		FullName: username,
		Username: username,
		Email:    srv.config.Get(settingpb.Sz_SZ_ADMIN_EMAIL),
		Password: srv.config.Get(settingpb.Sz_SZ_ADMIN_PASSWORD),
	}

	return a, a.Username != "" && a.Email != "" && a.Password != ""
}

// EnsureSuperAdmin makes the user of SZ_ADMIN_USERNAME a super admin when
// the platform has none, who then adds the others; the settings are not read
// once it has one. An account that exists is taken only if it has the
// password of the settings: anyone may have signed up with its name.
func (srv *IAMService) EnsureSuperAdmin(ctx context.Context) error {
	exists, err := srv.authz.HasSuperAdmin(ctx)
	if err != nil || exists {
		return err
	}

	a, ok := srv.adminOf()
	if !ok {
		szlog.Warnf("the platform has no super admin: %v", errAdminUnset)
		return nil
	}

	err = srv.tx.Do(ctx, func(ctx context.Context) error {
		return srv.makeSuperAdmin(ctx, a, false)
	})
	if err == nil {
		return nil
	}

	// another apiserver starting too may have made it meanwhile
	if exists, again := srv.authz.HasSuperAdmin(ctx); again == nil && exists {
		return nil
	}

	return err
}

// ResetSuperAdmin makes the user of SZ_ADMIN_USERNAME a super admin with the
// password of the settings: the way back in when nobody can sign in as one.
// It is never called for a request.
func (srv *IAMService) ResetSuperAdmin(ctx context.Context) error {
	a, ok := srv.adminOf()
	if !ok {
		return errAdminUnset
	}

	return srv.tx.Do(ctx, func(ctx context.Context) error {
		return srv.makeSuperAdmin(ctx, a, true)
	})
}

// makeSuperAdmin gives a the super admin role, its account created when it
// is missing. An account with another password is refused; with reset, one of
// the tenant that runs the platform takes the password of a.
func (srv *IAMService) makeSuperAdmin(ctx context.Context,
	a *iampb.CreateAccountRequest, reset bool) error {
	acc, err := srv.adminAccount(ctx, a)
	if err != nil {
		return err
	}

	if acc == nil {
		if acc, err = srv.createLocalAccount(ctx, a); err != nil {
			return err
		}

		return srv.grantSuperAdmin(ctx, acc.GetUserId(), nil)
	}

	member, err := srv.sentinezMember(ctx, acc.GetUserId())
	if err != nil {
		return err
	}

	if !checkPasswordHash(a.GetPassword(), acc.GetPasswordHash()) {
		if !reset || member == nil {
			return errAdminTaken
		}

		err = srv.setPassword(ctx, acc.GetId(), a.GetPassword())
		if err != nil {
			return err
		}
	}

	return srv.grantSuperAdmin(ctx, acc.GetUserId(), member)
}

// adminAccount returns the password account of a, nil without one.
func (srv *IAMService) adminAccount(ctx context.Context,
	a *iampb.CreateAccountRequest) (*iamrepos.AccountX, error) {
	acc, err := srv.findLocalAccount(ctx, a.GetUsername())
	if err != nil || acc != nil {
		return acc, err
	}

	return srv.findLocalAccount(ctx, a.GetEmail())
}

func (srv *IAMService) setPassword(ctx context.Context, accountId,
	password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return fmt.Errorf("SZ_ADMIN_PASSWORD: %w", err)
	}

	return srv.accounts.Update(ctx, &iamrepos.AccountX{
		Account: &iampb.Account{Id: accountId, PasswordHash: hash},
	})
}

// sentinezMember returns the membership of the user in the tenant that runs
// the platform, nil without one.
func (srv *IAMService) sentinezMember(ctx context.Context, userId string,
) (*platformpb.Member, error) {
	resp, err := srv.members.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{authz.SentinezTenantId}, UserId: userId,
	})
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	if len(resp.GetMembers()) == 0 {
		return nil, nil
	}

	return resp.GetMembers()[0], nil
}

// grantSuperAdmin makes the user a super admin; member is its membership of
// the tenant that runs the platform, nil without one.
func (srv *IAMService) grantSuperAdmin(ctx context.Context, userId string,
	member *platformpb.Member) error {
	szlog.Infof("user %s is made a super admin", userId)

	super := []typepb.Role{typepb.Role_ROLE_SUPER_ADMIN}
	if member != nil {
		return srv.members.Update(ctx,
			&platformpb.Member{Id: member.GetId(), Roles: super})
	}

	_, err := srv.members.Create(ctx, &platformpb.Member{
		TenantId: authz.SentinezTenantId, UserId: userId, Roles: super,
	})

	return err
}
