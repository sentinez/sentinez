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
	"context"
	"slices"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/tenant"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
)

// newSyncStore is a Memory whose synced map is not started: its writes
// apply locally, which runs the same change hook as a synced write.
func newSyncStore() *Memory {
	return newSyncStoreOf("")
}

// newSyncStoreOf newSyncStore with the internal domain edgeDomain.
func newSyncStoreOf(edgeDomain string) *Memory {
	m := newMemory(sources.New(&cluster.Cluster{}, nil), &space.Builder{
		Upstream: upstream.Maker{MaxConns: defaults.UpstreamMaxConns},
	}, tenant.Limits{},
		cdncache.NewMemory(_localCDNCacheSize, _localCDNCacheShare), edgeDomain)
	m.watch()

	return m
}

func newSetting(id, ns string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: id},
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Domain: ns},
		},
	}
}

// newerField appends to b, an encoded message, the field 90 of a newer
// version of it, unknown to this edge.
func newerField(b []byte) []byte {
	b = protowire.AppendTag(b, 90, protowire.VarintType)

	return protowire.AppendVarint(b, 1)
}

// newerSetting newSetting as a newer version writes it: its rule holds
// a field this edge does not know.
func newerSetting(id, ns string) *edgepb.Setting {
	s := newSetting(id, ns)
	expr := &secpb.Expression{}
	expr.ProtoReflect().SetUnknown(newerField(nil))
	s.Security = &edgepb.Security{Secrules: []*secpb.SecRule{
		{Id: "srule_1", Expr: expr},
	}}

	return s
}

func loadedNs(m *Memory, ns string) bool {
	_, ok := m.Space(ns)
	return ok
}

// runs the Space of namespace ns, an empty one when the edge serves none.
func runs(m *Memory, ns string) *space.Space {
	if s, ok := m.Space(ns); ok {
		return s
	}

	return &space.Space{}
}

type shareTest struct {
	name       string
	giveShares []*edgepb.Setting
	giveDelete string // a resource id, or none
	wantLoaded []string
	wantGone   []string
	wantOwners map[string]string
}

func shareTests() []shareTest {
	return []shareTest{
		{
			name:       "loads",
			giveShares: []*edgepb.Setting{newSetting("res-1", "ns-load")},
			wantLoaded: []string{"ns-load"},
			wantOwners: map[string]string{"ns-load": "res-1"},
		},
		{
			name: "rename unloads the old namespace",
			giveShares: []*edgepb.Setting{
				newSetting("res-1", "ns-old"), newSetting("res-1", "ns-new"),
			},
			wantLoaded: []string{"ns-new"},
			wantGone:   []string{"ns-old"},
			wantOwners: map[string]string{"ns-new": "res-1"},
		},
		{
			name:       "delete unloads",
			giveShares: []*edgepb.Setting{newSetting("res-1", "ns-del")},
			giveDelete: "res-1",
			wantGone:   []string{"ns-del"},
			wantOwners: map[string]string{},
		},
		{
			name: "namespace held by another resource",
			giveShares: []*edgepb.Setting{
				newSetting("res-1", "ns-dup"), newSetting("res-2", "ns-dup"),
			},
			giveDelete: "res-2",
			wantLoaded: []string{"ns-dup"},
			wantOwners: map[string]string{"ns-dup": "res-1"},
		},
	}
}

// refusedShareTests the shareTests of the settings this edge does not
// understand (refusals.go); each namespace its own, as the cases share
// the stores of the package.
func refusedShareTests() []shareTest {
	return []shareTest{
		{
			name: "refuses a setting it does not understand",
			giveShares: []*edgepb.Setting{
				newSetting("res-1", "ns-r1-old"),
				newerSetting("res-1", "ns-r1-new"),
			},
			wantLoaded: []string{"ns-r1-old"},
			wantGone:   []string{"ns-r1-new"},
			wantOwners: map[string]string{"ns-r1-old": "res-1"},
		},
		{
			name:       "refuses the first setting",
			giveShares: []*edgepb.Setting{newerSetting("res-1", "ns-r2")},
			wantGone:   []string{"ns-r2"},
			wantOwners: map[string]string{},
		},
	}
}

// inForceShareTests the shareTests of the changes following a refusal:
// they apply over the setting in force.
func inForceShareTests() []shareTest {
	return []shareTest{
		{
			name: "applies over the setting in force",
			giveShares: []*edgepb.Setting{
				newSetting("res-1", "ns-r3-old"),
				newerSetting("res-1", "ns-r3-new"),
				newSetting("res-1", "ns-r3-new"),
			},
			wantLoaded: []string{"ns-r3-new"},
			wantGone:   []string{"ns-r3-old"},
			wantOwners: map[string]string{"ns-r3-new": "res-1"},
		},
		{
			name: "delete unloads the setting in force",
			giveShares: []*edgepb.Setting{
				newSetting("res-1", "ns-r4-old"),
				newerSetting("res-1", "ns-r4-new"),
			},
			giveDelete: "res-1",
			wantGone:   []string{"ns-r4-old", "ns-r4-new"},
			wantOwners: map[string]string{},
		},
	}
}

func TestShareAppliesChanges(t *testing.T) {
	for _, tt := range slices.Concat(shareTests(), refusedShareTests(),
		inForceShareTests()) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			m := newSyncStore()
			for _, s := range tt.giveShares {
				m.share(ctx, s)
			}

			// deleting a missing key changes nothing
			require.NoError(t, m.src.Synced.Delete(ctx, tt.giveDelete))

			for _, ns := range tt.wantLoaded {
				assert.True(t, loadedNs(m, ns), ns)
			}

			for _, ns := range tt.wantGone {
				assert.False(t, loadedNs(m, ns), ns)
			}

			assert.Equal(t, tt.wantOwners, m.owners.All())
		})
	}
}

func TestShareSkipsUnchangedSetting(t *testing.T) {
	ctx := context.Background()
	m := newSyncStore()

	var changes int
	m.src.Synced.OnChange(func(id string, prev, next *edgepb.Setting) {
		changes++
		m.applySetting(id, prev, next)
	})

	m.share(ctx, newSetting("res-1", "sync-same"))
	m.share(ctx, newSetting("res-1", "sync-same"))

	assert.Equal(t, 1, changes)
}

func TestShareWithoutTenantIdStaysLocal(t *testing.T) {
	m := newSyncStore()

	m.share(context.Background(), newSetting("", "sync-local"))

	assert.True(t, loadedNs(m, "sync-local"))
	_, ok := m.src.Synced.Load("")
	assert.False(t, ok)
}

func TestShareDefaultTenantIdStaysLocal(t *testing.T) {
	m := newSyncStore()

	m.share(context.Background(),
		newSetting(defaults.TenantId, "sync-default"))

	assert.True(t, loadedNs(m, "sync-default"))
	_, ok := m.src.Synced.Load(defaults.TenantId)
	assert.False(t, ok)
}

func TestCentralReleaseRestoresFileSetting(t *testing.T) {
	tests := []struct {
		name      string
		giveShare *edgepb.Setting
		giveNext  *edgepb.Setting // centraldata's next setting of rsrc_1
		wantOwner string
	}{
		{"local, deleted", newSetting("", "rel-local"), nil, ""},
		{"synced, deleted", newSetting("tnt_1", "rel-synced"), nil, "tnt_1"},
		{
			"local, renamed", newSetting("", "rel-renamed"),
			newSetting("tnt_1", "rel-renamed-new"), "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			ns := tt.giveShare.GetIngress().GetResource().GetDomain()
			m := newSyncStore()
			m.share(ctx, tt.giveShare)
			require.NoError(t, m.src.Central.Store(ctx, "rsrc_1",
				newSetting("tnt_1", ns)))
			require.Equal(t, "rsrc_1", heldBy(m.owners, ns),
				"centraldata outranks")

			if tt.giveNext == nil {
				require.NoError(t, m.src.Central.Delete(ctx, "rsrc_1"))
			} else {
				require.NoError(t,
					m.src.Central.Store(ctx, "rsrc_1", tt.giveNext))
			}

			assert.True(t, loadedNs(m, ns))
			assert.Equal(t, tt.wantOwner, heldBy(m.owners, ns))
		})
	}
}

func TestCentralReleaseRestoresSettingInForce(t *testing.T) {
	ctx := context.Background()
	m := newSyncStore()
	m.share(ctx, newSetting("tnt_1", "rel-in-force"))
	m.share(ctx, newerSetting("tnt_1", "rel-in-force"))
	require.NoError(t, m.src.Central.Store(ctx, "rsrc_1",
		newSetting("tnt_1", "rel-in-force")))

	require.NoError(t, m.src.Central.Delete(ctx, "rsrc_1"))

	st, err := m.Setting("rel-in-force")
	require.NoError(t, err)
	assert.Empty(t, st.GetSecurity().GetSecrules(),
		"the setting in force, not the refused one")
	assert.Equal(t, "tnt_1", heldBy(m.owners, "rel-in-force"))
}

func TestCentralReleaseWithoutFileSetting(t *testing.T) {
	ctx := context.Background()
	m := newSyncStore()
	require.NoError(t, m.src.Central.Store(ctx, "rsrc_1",
		newSetting("tnt_1", "rel-none")))

	require.NoError(t, m.src.Central.Delete(ctx, "rsrc_1"))

	assert.False(t, loadedNs(m, "rel-none"))
}

// holders tell who holds a key: directory.Claims, directory.Hosts.
type holders interface {
	Holder(key string) (string, bool)
}

// heldBy the holder of key in h, "" when none.
func heldBy(h holders, key string) string {
	holder, _ := h.Holder(key)

	return holder
}
