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

package memory

import (
	"fmt"
	"testing"

	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rulesetOf a ruleset told from another by its paranoia level.
func rulesetOf(level uint32) *secpb.Setting {
	return &secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs:    &secpb.Crs{ParanoiaLevel: level},
	}
}

func rulesetRow(
	t *testing.T, id, resource string, level uint32,
) *centraldatapb.Change {
	t.Helper()

	return upsertOf(t, sztable.SecuritySecRulesets, id,
		&securitypb.SecRuleset{
			Id:      id,
			Owner:   &typepb.Owner{ResourceId: resource},
			Setting: rulesetOf(level),
		})
}

// rulesetLevel the paranoia level of the ruleset ns runs, 0 for none.
func rulesetLevel(t *testing.T, m *Memory, ns string) uint32 {
	t.Helper()

	st, err := m.setting.Load(ns)
	require.NoError(t, err)

	return st.GetSecurity().GetRuleset().GetCrs().GetParanoiaLevel()
}

func deleteRuleset(id string) *centraldatapb.Change {
	return &centraldatapb.Change{
		Table: sztable.SecuritySecRulesets.String(),
		Op:    centraldatapb.Change_OP_DELETE,
		Id:    id,
	}
}

func TestApplyDeleteOfTheRuleset(t *testing.T) {
	const ns = "central-ruleset-del.example"
	m := newSyncStore()
	sink := m.CentralSink()
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", ns),
		rulesetRow(t, "srset_1", "rsrc_1", 3),
	}))
	require.Equal(t, uint32(3), rulesetLevel(t, m, ns))

	require.NoError(t, sink.Apply(deleteRuleset("srset_1")))

	assert.Zero(t, rulesetLevel(t, m, ns))
}

// A resync, by a new leader too, brings back no ruleset the tables lack.
func TestReplaceWithoutTheRuleset(t *testing.T) {
	const ns = "central-ruleset-resync.example"
	m := newSyncStore()
	resource := resourceRow(t, "rsrc_1", "tnt_1", ns)
	require.NoError(t, m.CentralSink().Replace([]*centraldatapb.Change{
		resource, rulesetRow(t, "srset_1", "rsrc_1", 3),
	}))

	require.NoError(t, m.CentralSink().Replace(
		[]*centraldatapb.Change{resource}))

	assert.Zero(t, rulesetLevel(t, m, ns))
}

// A resource taking the namespace another one leaves in the same snapshot
// does not inherit its ruleset, whichever is rebuilt first.
func TestReplaceReusedNamespace(t *testing.T) {
	for i := range 40 {
		ns := fmt.Sprintf("central-reused-%d.example", i)
		m := newSyncStore()
		sink := m.CentralSink()
		require.NoError(t, sink.Replace([]*centraldatapb.Change{
			resourceRow(t, "rsrc_1", "tnt_1", ns),
			rulesetRow(t, "srset_1", "rsrc_1", 3),
		}))

		require.NoError(t, sink.Replace([]*centraldatapb.Change{
			resourceRow(t, "rsrc_2", "tnt_2", ns),
		}))

		require.Equal(t, "rsrc_2", heldBy(m.owners, ns))
		require.Zero(t, rulesetLevel(t, m, ns), "run %d", i)
	}
}

// The ruleset of the file, synced or not, stays the base: it is served
// while the tables hold none.
func TestRulesetOfTheFileStays(t *testing.T) {
	tests := []struct {
		name       string
		giveTenant string
	}{
		{name: "synced", giveTenant: "tnt_1"},
		{name: "local"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns := "central-ruleset-" + tt.name + ".example"
			m := newSyncStore()
			file := newSetting(tt.giveTenant, ns)
			file.Security = &edgepb.Security{Ruleset: rulesetOf(1)}
			m.share(t.Context(), file)
			sink := m.CentralSink()

			require.NoError(t, sink.Replace([]*centraldatapb.Change{
				resourceRow(t, "rsrc_1", "tnt_1", ns),
			}))
			assert.Equal(t, uint32(1), rulesetLevel(t, m, ns))

			require.NoError(t, sink.Apply(
				rulesetRow(t, "srset_1", "rsrc_1", 3)))
			assert.Equal(t, uint32(3), rulesetLevel(t, m, ns))

			require.NoError(t, sink.Apply(deleteRuleset("srset_1")))
			assert.Equal(t, uint32(1), rulesetLevel(t, m, ns))
		})
	}
}
