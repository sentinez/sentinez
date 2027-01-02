// Copyright 2026 Sentinéz Labs.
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

package space

import (
	"context"
	"testing"

	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/central"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _termDomain = "central-term.example"

// termRows a snapshot of one resource and its rules.
func termRows(t *testing.T, rules ...string) []*centraldatapb.Change {
	t.Helper()

	changes := []*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", _termDomain)}
	for _, id := range rules {
		changes = append(changes,
			ruleRow(t, id, "rsrc_1", typepb.Status_STATUS_ACTIVE))
	}

	return changes
}

// The two sinks write the same map, as the leaders of a zone do through
// the cluster: the last write wins, whoever leads.
func TestReplaceRepairsTheWriteOfADeposedLeader(t *testing.T) {
	tests := []struct {
		name      string
		giveStale []*centraldatapb.Change
	}{
		{name: "older rules", giveStale: termRows(t, "srule_old")},
		{name: "resource removed", giveStale: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newSyncRegistry()
			deposed, leader := sinkOf(r), sinkOf(r)
			snapshot := termRows(t, "srule_new")

			require.NoError(t, leader.Replace(snapshot))
			require.NoError(t, deposed.Replace(tt.giveStale))
			require.NotEqual(t, []string{"srule_new"},
				ruleIds(r, _termDomain), "the stale write won")

			require.NoError(t, leader.Replace(snapshot))

			assert.Equal(t, []string{"srule_new"}, ruleIds(r, _termDomain))
		})
	}
}

// The term ends as the first of the resources is written: the others stay.
func TestRebuildStopsWithTheTerm(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	r := newSyncRegistry()
	var written int
	r.src.Central.OnChange(func(string, *edgepb.Setting, *edgepb.Setting) {
		written++
		cancel()
	})

	sink := central.NewSink(ctx, r.src)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-term-1.example"),
		resourceRow(t, "rsrc_2", "tnt_1", "central-term-2.example"),
		resourceRow(t, "rsrc_3", "tnt_1", "central-term-3.example"),
	}))

	assert.Equal(t, 1, written)
}
