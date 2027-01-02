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
	"encoding/base64"
	"strconv"
	"testing"

	"github.com/sentinez/common/szconfig"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	accountmock "github.com/sentinez/controlplane/apps/iam/v1/repos/accounts/mock"
	usersmock "github.com/sentinez/controlplane/apps/iam/v1/repos/users/mock"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	_loginName = "root.admin"
	_loginPass = "correct horse"
)

// fromAddr is a context of a request the gateway got from addr.
func fromAddr(t *testing.T, forwarded string) context.Context {
	t.Helper()

	return metadata.NewIncomingContext(t.Context(),
		metadata.Pairs("x-forwarded-for", forwarded))
}

// loginService is a service with the account of _loginName.
func loginService(t *testing.T) *IAMService {
	t.Helper()

	secret := base64.StdEncoding.EncodeToString([]byte("congchualunglinh"))
	szconfig.SetEnv(settingpb.Sz_SZ_SECRET_KEY, secret)

	hash, err := hashPassword(_loginPass)
	require.NoError(t, err)

	accounts := accountmock.NewMockIAccount(t)
	accounts.EXPECT().GetByProvider(mock.Anything,
		iampb.Provider_PROVIDER_LOCAL, _loginName).
		Return(&iamrepos.AccountX{Account: &iampb.Account{
			UserId: _me, PasswordHash: hash}}, nil).Maybe()
	users := usersmock.NewMockIUser(t)
	users.EXPECT().Get(mock.Anything, _me).
		Return(&iampb.User{Id: _me}, nil).Maybe()

	return New(&settingpb.Config{}, nil, nil, users, accounts, nil, nil)
}

func loginAs(username, password string) *iampb.LoginRequest {
	return &iampb.LoginRequest{EmailOrUsername: username, Password: password}
}

func TestLoginPassword(t *testing.T) {
	tests := []struct {
		name     string
		give     string
		wantCode codes.Code
	}{
		{"right password", _loginPass, codes.OK},
		{"wrong password", "wrong password", codes.Unauthenticated},
		{"a prefix of it", "correct", codes.Unauthenticated},
		{"none", "", codes.Unauthenticated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := loginService(t).Login(t.Context(),
				loginAs(_loginName, tt.give))

			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, err == nil, resp.GetAccessToken() != "")
		})
	}
}

// wrongPasswords fails n logins of username from the address.
func wrongPasswords(t *testing.T, svc *IAMService, addr, username string, n int,
) {
	t.Helper()

	for range n {
		_, err := svc.Login(fromAddr(t, addr), loginAs(username, "wrong one"))
		require.Equal(t, codes.Unauthenticated, status.Code(err))
	}
}

func TestLoginBlocksAfterFailures(t *testing.T) {
	svc := loginService(t)

	wrongPasswords(t, svc, "10.0.0.1", _loginName, _accountFailures)

	// even the right password: guessing is stopped, not only slowed
	_, err := svc.Login(fromAddr(t, "10.0.0.1"),
		loginAs(_loginName, _loginPass))
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestLoginBlockIsPerClient(t *testing.T) {
	svc := loginService(t)
	wrongPasswords(t, svc, "10.0.0.1", _loginName, _accountFailures)

	_, err := svc.Login(fromAddr(t, "10.0.0.2"),
		loginAs(_loginName, _loginPass))

	assert.NoError(t, err)
}

func TestLoginBlockIsPerAccount(t *testing.T) {
	svc := loginService(t)
	wrongPasswords(t, svc, "10.0.0.1", _loginName, _accountFailures)

	// another account from the same client is not locked by that
	other := attemptOf(fromAddr(t, "10.0.0.1"), "someone.else")

	assert.NoError(t, svc.limits.check(other))
}

func TestLoginSuccessForgetsTheAccountFailures(t *testing.T) {
	svc := loginService(t)
	ctx := fromAddr(t, "10.0.0.1")

	wrongPasswords(t, svc, "10.0.0.1", _loginName, _accountFailures-1)
	_, err := svc.Login(ctx, loginAs(_loginName, _loginPass))
	require.NoError(t, err)

	wrongPasswords(t, svc, "10.0.0.1", _loginName, _accountFailures-1)
}

func TestLoginBlocksAClientSprayingAccounts(t *testing.T) {
	svc := loginService(t)

	for i := range _clientFailures {
		svc.limits.fail(attemptOf(fromAddr(t, "10.0.0.1"),
			"user"+strconv.Itoa(i)))
	}

	_, err := svc.Login(fromAddr(t, "10.0.0.1"), loginAs("fresh.name", "x"))
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestLoginCanNotEscapeBySpoofingForwardedFor(t *testing.T) {
	svc := loginService(t)

	// the client writes the first hops; the last is what the gateway saw
	for i := range _accountFailures {
		forged := "1.1.1." + string(rune('0'+i)) + ", 10.0.0.1"
		_, _ = svc.Login(fromAddr(t, forged), loginAs(_loginName, "wrong one"))
	}

	_, err := svc.Login(fromAddr(t, "7.7.7.7, 10.0.0.1"),
		loginAs(_loginName, _loginPass))

	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestLocalAccountsFailureCounts(t *testing.T) {
	accounts := accountmock.NewMockIAccount(t)
	accounts.EXPECT().GetByProvider(mock.Anything, mock.Anything,
		mock.Anything).Return((*iamrepos.AccountX)(nil), assert.AnError)
	secret := base64.StdEncoding.EncodeToString([]byte("congchualunglinh"))
	szconfig.SetEnv(settingpb.Sz_SZ_SECRET_KEY, secret)
	svc := New(&settingpb.Config{}, nil, nil, nil, accounts, nil, nil)

	for range _accountFailures {
		_, err := svc.Login(fromAddr(t, "10.0.0.1"),
			loginAs("nobody@example.com", "whatever1"))
		require.Error(t, err)
	}

	_, err := svc.Login(fromAddr(t, "10.0.0.1"),
		loginAs("nobody@example.com", "whatever1"))
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}
