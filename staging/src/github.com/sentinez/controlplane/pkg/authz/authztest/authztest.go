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

// Package authztest builds the contexts of authorized calls for tests of the
// services, as the authorization interceptor would.
package authztest

import (
	"context"
	"testing"

	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/require"
)

// SuperAdminId is the user of [SuperAdmin].
const SuperAdminId = "user_super"

// superAdmin is the one membership of every user.
type superAdmin struct{}

func (superAdmin) List(context.Context, *platformpb.ListMemberRequest,
) (*platformpb.ListMemberResponse, error) {
	return &platformpb.ListMemberResponse{Members: []*platformpb.Member{
		SentinezMember("mem_super", SuperAdminId,
			typepb.Role_ROLE_SUPER_ADMIN)}}, nil
}

// SentinezMember returns a member of the tenant that runs the platform.
func SentinezMember(id, userId string, role typepb.Role) *platformpb.Member {
	return &platformpb.Member{
		Id: id, UserId: userId, TenantId: authz.SentinezTenantId,
		Roles: []typepb.Role{role},
	}
}

// SuperAdmin returns the context of a call of a super admin, whose
// membership is already read: the checks pass without a member repo.
func SuperAdmin(t testing.TB) context.Context {
	t.Helper()

	ctx, err := authz.New(superAdmin{}, nil).RequireAny(
		headerstest.User(t.Context(), SuperAdminId),
		&typepb.XMethod{NoRole: true})
	require.NoError(t, err)

	return ctx
}
