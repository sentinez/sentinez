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

package memberrepo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// TestLivePartnerAccess stores, reads and clears the access of a partner in
// the database of SZ_TEST_PG_URI, skipped without.
func TestLivePartnerAccess(t *testing.T) {
	ctx := context.Background()
	repo, err := New(ctx, postgres.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	access := &typepb.PartnerAccess{Grants: []*typepb.FeatureGrant{{
		Feature: typepb.Feature_FEATURE_SEC_RULE,
		Permissions: []typepb.Permission{
			typepb.Permission_PERMISSION_READ,
			typepb.Permission_PERMISSION_WRITE},
	}}}
	created, err := repo.Create(ctx, &platformpb.Member{
		UserId:        fmt.Sprintf("user_%d", time.Now().UnixNano()),
		TenantId:      "tnt_1",
		Roles:         []typepb.Role{typepb.Role_ROLE_PARTNER},
		PartnerAccess: access,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, created.GetId()) })
	assert.True(t, proto.Equal(access, created.GetPartnerAccess()))

	require.NoError(t, repo.Update(ctx, &platformpb.Member{
		Id:    created.GetId(),
		Roles: []typepb.Role{typepb.Role_ROLE_MEMBER},
	}))
	got, err := repo.Get(ctx, created.GetId())
	require.NoError(t, err)
	assert.Nil(t, got.GetPartnerAccess())
	assert.Equal(t, []typepb.Role{typepb.Role_ROLE_MEMBER}, got.GetRoles())
}
