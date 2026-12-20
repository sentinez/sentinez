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

package notificationrepo

import (
	"context"
	"testing"

	"github.com/sentinez/pkg/szstorage/dbx/dbxtest"
	"github.com/sentinez/pkg/szstorage/dbx/platform/postgres"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/communication/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// TestLiveCreateReturnsStoredRow checks that Create returns the row as
// stored: the times are those of the database, as Get reads them.
func TestLiveCreateReturnsStoredRow(t *testing.T) {
	ctx := context.Background()
	repo, err := New(ctx, postgres.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	created, err := repo.Create(ctx, &pb.Notification{
		TenantId: "tnt_1",
		Event: &observepb.Notification{
			Title: "cert", Message: "expires soon",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, created.GetId()) })

	got, err := repo.Get(ctx, created.GetId())
	require.NoError(t, err)

	assert.NotZero(t, created.GetMetadata().GetCreatedAt().AsTime())
	assert.True(t, proto.Equal(got, created), "got %v, created %v",
		got, created)
}
