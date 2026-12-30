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

package ceremonyrepo

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// liveRepo the repo of the database of SZ_TEST_PG_URI, keeping a
// ceremony for ttl; skipped without.
func liveRepo(t *testing.T, ttl time.Duration) *Ceremonies {
	t.Helper()

	return liveRepoOfKey(t, ttl, 'k')
}

// liveRepoOfKey liveRepo, sealing under a data key of 32 bytes b.
func liveRepoOfKey(t *testing.T, ttl time.Duration, b byte) *Ceremonies {
	t.Helper()

	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32))
	sealer, err := seal.NewSealer(key)
	require.NoError(t, err)

	repo, err := New(
		context.Background(),
		postgres.New(dbxtest.LiveConfig(t)),
		sealer,
		ttl,
	)
	require.NoError(t, err)

	return repo
}

// liveId an id of no other test run.
func liveId(name string) string {
	return fmt.Sprintf("sess_%s_%d", name, time.Now().UnixNano())
}

func TestLiveTakeOnce(t *testing.T) {
	ctx, repo, id := context.Background(), liveRepo(t, time.Minute),
		liveId("once")
	give := &iampb.PasskeyCeremony{
		Session: []byte(`{"challenge":"challenge-1"}`),
		Registration: &iampb.PasskeyRegistration{
			UserId: "user_1", Email: "bob@x.io", Handle: "handle-1",
		},
	}
	require.NoError(t, repo.Save(ctx, id, give))

	got, err := repo.Take(ctx, id)
	require.NoError(t, err)
	assert.True(t, proto.Equal(give, got), "got %v", got)

	_, err = repo.Take(ctx, id)
	assert.ErrorIs(t, err, szerror.ErrNotFound)
}

// TestLiveCeremonySealed checks that the stored ceremony shows nothing of
// it, and opens under its data key only.
func TestLiveCeremonySealed(t *testing.T) {
	ctx, repo, id := context.Background(), liveRepo(t, time.Minute),
		liveId("sealed")
	require.NoError(t, repo.Save(ctx, id, &iampb.PasskeyCeremony{
		Registration: &iampb.PasskeyRegistration{Email: "bob@x.io"},
	}))

	var stored string
	require.NoError(t, repo.storage.Query(ctx,
		sq.Select(iampb.PasskeyCeremonyRecord_Ceremony).
			From(repo.storage.Table().String()).
			Where(sq.Eq{iampb.PasskeyCeremonyRecord_Id: id}),
		&stored))
	assert.NotContains(t, stored, "bob@x.io")

	_, err := liveRepoOfKey(t, time.Minute, 'o').Take(ctx, id)
	assert.ErrorIs(t, err, seal.ErrOpen)
}

func TestLiveTakeExpired(t *testing.T) {
	ctx, repo, id := context.Background(), liveRepo(t, -time.Second),
		liveId("expired")
	require.NoError(t, repo.Save(ctx, id, &iampb.PasskeyCeremony{}))

	_, err := repo.Take(ctx, id)

	assert.ErrorIs(t, err, szerror.ErrNotFound)
}

// TestLiveTakeByOneReplica checks that of the replicas answering the same
// ceremony at once, one only takes it.
func TestLiveTakeByOneReplica(t *testing.T) {
	ctx, id := context.Background(), liveId("replicas")
	replicas := []*Ceremonies{
		liveRepo(t, time.Minute), liveRepo(t, time.Minute),
		liveRepo(t, time.Minute), liveRepo(t, time.Minute),
	}
	require.NoError(t, replicas[0].Save(ctx, id, &iampb.PasskeyCeremony{}))

	var taken atomic.Int32
	var wg sync.WaitGroup
	for _, replica := range replicas {
		wg.Go(func() {
			if _, err := replica.Take(ctx, id); err == nil {
				taken.Add(1)
			}
		})
	}
	wg.Wait()

	assert.EqualValues(t, 1, taken.Load())
}
