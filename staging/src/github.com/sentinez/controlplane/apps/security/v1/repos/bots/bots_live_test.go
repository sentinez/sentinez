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

package bots

import (
	"context"
	"testing"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLiveBots stores, finds, updates and deletes a bot in the database of
// SZ_TEST_PG_URI; skipped without.
func TestLiveBots(t *testing.T) {
	ctx := context.Background()
	repo, err := New(ctx, postgres.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	bot, err := repo.Create(ctx, &observepb.Bot{
		Name: "Livebot", Provider: "Acme",
		UserAgents: []string{"Livebot"}, Ips: []string{"192.0.2.0/24"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, bot.GetId()) })
	assert.NotNil(t, bot.GetMetadata().GetCreatedAt())
	assert.Equal(t, []string{"192.0.2.0/24"}, bot.GetIps())

	bot.Tags, bot.Name = []string{"search"}, "ignored"
	require.NoError(t, repo.Update(ctx, bot, []string{"tags"}))
	got, err := repo.Get(ctx, bot.GetId())
	require.NoError(t, err)
	assert.Equal(t, "Livebot", got.GetName())
	assert.Equal(t, []string{"search"}, got.GetTags())

	assertListed(t, repo.(*Bots), bot.GetId())

	require.NoError(t, repo.Delete(ctx, bot.GetId()))
	_, err = repo.Get(ctx, bot.GetId())
	assert.ErrorIs(t, err, szerror.ErrNotFound)
}

// assertListed checks that the queries matching the bot of id list it.
func assertListed(t *testing.T, repo *Bots, id string) {
	t.Helper()

	for query, want := range map[string]bool{
		"": true, "LIVEB": true, "acme": true, "none%": false,
	} {
		found, total, err := repo.List(context.Background(),
			&securitypb.ListBotsRequest{Query: query,
				Page: &typepb.Pages{Index: 1, Size: 100, Total: true}})
		require.NoError(t, err)
		assert.Len(t, found, int(total))

		ids := make([]string, 0, len(found))
		for _, bot := range found {
			ids = append(ids, bot.GetId())
		}
		assert.Equal(t, want, assert.ObjectsAreEqual([]string{id}, ids),
			"query %q lists %v", query, ids)
	}
}
