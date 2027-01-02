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
	"testing"

	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/central"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// namedSetting the setting of resource id for ns, told by its name.
func namedSetting(id, ns, name string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_1"},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: id, Domain: ns, Name: name,
		}},
	}
}

func ctlSetting(id, ns string, revision uint64) *edgepb.ManagedSetting {
	return &edgepb.ManagedSetting{
		Setting: namedSetting(id, ns, "ctl"), Revision: revision,
	}
}

// running the name of the setting ns runs, "" for none.
func running(m *Memory, ns string) string {
	st, err := m.Setting(ns)
	if err != nil {
		return ""
	}

	return st.GetIngress().GetResource().GetName()
}

// tiers puts and removes the setting of each source for a namespace.
type tiers struct {
	m    *Memory
	sink *central.Sink
	ns   string
	rows []*centraldatapb.Change
}

func newTiers(t *testing.T, ns string) *tiers {
	m := newSyncStore()

	return &tiers{m: m, sink: sinkOf(m), ns: ns,
		rows: []*centraldatapb.Change{
			resourceRow(t, "rsrc_1", "tnt_1", ns),
		}}
}

func (s *tiers) do(t *testing.T, step string) {
	t.Helper()
	ctx := t.Context()

	switch step {
	case "+file":
		s.m.share(ctx, namedSetting("rsrc_f", s.ns, "file"))
	case "-file":
		require.NoError(t, s.m.src.Synced.Delete(ctx, "tnt_1"))
	case "+ctl":
		s.m.src.ReplaceManaged(ctx, []*edgepb.ManagedSetting{
			ctlSetting("rsrc_1", s.ns, 1),
		})
	case "-ctl":
		s.m.src.ReplaceManaged(ctx, nil)
	case "+central":
		require.NoError(t, s.sink.Replace(s.rows))
	case "-central":
		require.NoError(t, s.sink.Replace(nil))
	}
}

type precedenceTest struct {
	name  string
	steps []string
	want  edgepb.SettingSource
}

func precedenceTests() []precedenceTest {
	return []precedenceTest{
		{"file", []string{"+file"}, sources.File},
		{"ctl over file", []string{"+file", "+ctl"}, sources.Ctl},
		{"file under ctl", []string{"+ctl", "+file"}, sources.Ctl},
		{"back to file", []string{"+file", "+ctl", "-ctl"}, sources.File},
		{"late file back", []string{"+ctl", "+file", "-ctl"}, sources.File},
		{"file gone under ctl", []string{"+file", "+ctl", "-file"},
			sources.Ctl},
		{"central over ctl", []string{"+ctl", "+central"}, sources.Central},
		{"ctl under central", []string{"+central", "+ctl"}, sources.Central},
		{"back to ctl", []string{"+file", "+ctl", "+central", "-central"},
			sources.Ctl},
		{"late ctl back", []string{"+file", "+central", "+ctl", "-central"},
			sources.Ctl},
		{"ctl gone under central of the same id",
			[]string{"+ctl", "+central", "-ctl"}, sources.Central},
		{"all but file gone",
			[]string{"+file", "+ctl", "+central", "-ctl", "-central"},
			sources.File},
		{"none", []string{"+ctl", "-ctl"}, 0},
	}
}

// TestPrecedence the higher source is served whatever the order they come
// and go in; the one of centraldata has the name "".
func TestPrecedence(t *testing.T) {
	for _, tt := range precedenceTests() {
		t.Run(tt.name, func(t *testing.T) {
			s := newTiers(t, "precedence.example")
			for _, step := range tt.steps {
				s.do(t, step)
			}

			holder, held := s.m.owners.Holder(s.ns)
			require.Equal(t, tt.want != 0, held)
			require.Equal(t, held, loadedNs(s.m, s.ns))
			if held {
				assert.Equal(t, tt.want, s.m.src.Of(holder, s.ns))
			}

			want := map[edgepb.SettingSource]string{
				sources.File: "file", sources.Ctl: "ctl"}[tt.want]
			assert.Equal(t, want, running(s.m, s.ns))
		})
	}
}

func TestReplaceManagedRenames(t *testing.T) {
	m := newSyncStore()
	m.src.ReplaceManaged(t.Context(), []*edgepb.ManagedSetting{
		ctlSetting("rsrc_1", "old.example", 1)})
	m.src.ReplaceManaged(t.Context(), []*edgepb.ManagedSetting{
		ctlSetting("rsrc_1", "new.example", 2)})

	assert.False(t, loadedNs(m, "old.example"))
	assert.True(t, loadedNs(m, "new.example"))
}

// TestReplaceManagedOverDeposed the older setting a deposed leader wrote is
// replaced though the store did not change.
func TestReplaceManagedOverDeposed(t *testing.T) {
	m := newSyncStore()
	all := []*edgepb.ManagedSetting{ctlSetting("rsrc_1", "dep.example", 2)}
	m.src.ReplaceManaged(t.Context(), all)

	stale := ctlSetting("rsrc_1", "dep.example", 1)
	stale.Setting.Ingress.Resource.Name = "stale"
	require.NoError(t, m.src.Managed.Store(t.Context(), "rsrc_1", stale))
	require.Equal(t, "stale", running(m, "dep.example"))

	m.src.ReplaceManaged(t.Context(), all)
	assert.Equal(t, "ctl", running(m, "dep.example"))
}

func TestReplaceManagedAfterTheTerm(t *testing.T) {
	m := newSyncStore()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	m.src.ReplaceManaged(ctx, []*edgepb.ManagedSetting{
		ctlSetting("rsrc_1", "term.example", 1)})
	assert.False(t, loadedNs(m, "term.example"))
}

func TestSeedManagedKeepsNewer(t *testing.T) {
	m := newSyncStore()
	m.src.SeedManaged(t.Context(), []*edgepb.ManagedSetting{
		ctlSetting("rsrc_1", "seed.example", 3)})
	old := ctlSetting("rsrc_1", "seed.example", 2)
	old.Setting.Ingress.Resource.Name = "old"

	m.src.SeedManaged(t.Context(), []*edgepb.ManagedSetting{old})

	assert.Equal(t, "ctl", running(m, "seed.example"))
}

func badRule(s *edgepb.ManagedSetting) *edgepb.ManagedSetting {
	s.Setting.Security = &edgepb.Security{Secrules: []*secpb.SecRule{{
		Id: "srule_1", Script: "not lua", Status: 1,
	}}}

	return s
}

func statesOf(entries []*Entry) map[edgepb.SettingSource]edgepb.SettingState {
	states := make(map[edgepb.SettingSource]edgepb.SettingState)
	for _, e := range entries {
		states[e.Source] = e.State
	}

	return states
}

func TestCatalogStates(t *testing.T) {
	s := newTiers(t, "catalog.example")
	s.do(t, "+file")
	stored := []*edgepb.ManagedSetting{ctlSetting("rsrc_1", s.ns, 1)}

	assert.Equal(t, map[edgepb.SettingSource]edgepb.SettingState{
		sources.File: edgepb.SettingState_SETTING_STATE_LOADED,
		sources.Ctl:  edgepb.SettingState_SETTING_STATE_PENDING,
	}, statesOf(s.m.Catalog(stored)), "stored, not received")

	s.do(t, "+ctl")
	assert.Equal(t, map[edgepb.SettingSource]edgepb.SettingState{
		sources.File: edgepb.SettingState_SETTING_STATE_SHADOWED,
		sources.Ctl:  edgepb.SettingState_SETTING_STATE_LOADED,
	}, statesOf(s.m.Catalog(stored)))

	s.do(t, "+central")
	entries := s.m.Catalog(stored)
	assert.Equal(t, map[edgepb.SettingSource]edgepb.SettingState{
		sources.File:    edgepb.SettingState_SETTING_STATE_SHADOWED,
		sources.Ctl:     edgepb.SettingState_SETTING_STATE_SHADOWED,
		sources.Central: edgepb.SettingState_SETTING_STATE_LOADED,
	}, statesOf(entries))
	assert.Equal(t, sources.Central, entries[0].Source, "the higher first")
}

// A write made from an entry replaces its revision: the setting must be the
// one of that revision, not the older one this edge still runs.
func TestCatalogGivesTheStoredSetting(t *testing.T) {
	const ns = "stale.example"

	m := newSyncStore()
	m.src.ReplaceManaged(t.Context(), []*edgepb.ManagedSetting{
		ctlSetting("rsrc_1", ns, 1),
	})
	require.Equal(t, "ctl", running(m, ns))

	newer := ctlSetting("rsrc_1", ns, 2)
	newer.Setting.Ingress.Resource.Name = "newer"

	entries := m.Catalog([]*edgepb.ManagedSetting{newer})
	require.Len(t, entries, 1)
	assert.Equal(t, uint64(2), entries[0].Managed.GetRevision())
	assert.Equal(t, "newer", entries[0].Resource().GetName())
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_PENDING,
		entries[0].State)
}

func TestCatalogRejected(t *testing.T) {
	m := newSyncStore()
	stored := []*edgepb.ManagedSetting{
		badRule(ctlSetting("rsrc_1", "rejected.example", 1))}
	m.src.ReplaceManaged(t.Context(), stored)

	entries := m.Catalog(stored)
	require.Len(t, entries, 1)
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_REJECTED,
		entries[0].State)
	assert.NotEmpty(t, entries[0].Error)

	stored[0] = ctlSetting("rsrc_1", "rejected.example", 2)
	m.src.ReplaceManaged(t.Context(), stored)
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_LOADED,
		m.Catalog(stored)[0].State)
}

func TestCatalogNewerVersion(t *testing.T) {
	m := newSyncStore()
	s := newerSetting("tnt_1", "newer.example")
	s.Ingress.Resource.Id = "rsrc_1"
	stored := []*edgepb.ManagedSetting{{Setting: s, Revision: 1}}
	m.src.ReplaceManaged(t.Context(), stored)

	assert.False(t, loadedNs(m, "newer.example"))
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_REJECTED,
		m.Catalog(stored)[0].State)
}

func TestCatalogHidesTheCertificates(t *testing.T) {
	m := newSyncStore()
	s := newSetting("tnt_1", "tls.example")
	s.Ingress.Tls = &edgepb.Tls{
		UpstreamCas: []*edgepb.Certificate{{Pem: "sealed"}}}
	m.share(t.Context(), s)

	entries := m.Catalog(nil)
	require.Len(t, entries, 1)
	assert.Nil(t, entries[0].Managed.GetSetting().GetIngress().GetTls())
	assert.NotNil(t, s.GetIngress().GetTls(), "the one held is not changed")
}

func TestCheck(t *testing.T) {
	s := newTiers(t, "central.example")
	s.do(t, "+central")
	s.m.share(t.Context(), namedSetting("rsrc_f", "file.example", "file"))
	stored := []*edgepb.ManagedSetting{
		ctlSetting("rsrc_2", "ctl.example", 1)}

	tests := []struct {
		name    string
		give    *edgepb.Setting
		wantErr error
	}{
		{"free", namedSetting("rsrc_3", "free.example", ""), nil},
		{"itself", namedSetting("rsrc_2", "ctl.example", ""), nil},
		{"over the file", namedSetting("rsrc_3", "file.example", ""), nil},
		{"held", namedSetting("rsrc_3", "ctl.example", ""), ErrHeld},
		{"central namespace", namedSetting("rsrc_3", "central.example", ""),
			ErrCentral},
		{"central id", namedSetting("rsrc_1", "free.example", ""),
			ErrCentral},
		{"none", &edgepb.Setting{}, errNoNamespace},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res := tt.give.GetIngress().GetResource(); res != nil {
				res.Namespace = res.GetDomain()
			}

			require.ErrorIs(t, s.m.Check(tt.give, stored), tt.wantErr)
		})
	}
}

// TestCheckStoresNothing the proxies it builds are closed, and what the
// namespace runs is not changed.
func TestCheckStoresNothing(t *testing.T) {
	const ns, target = "check.example", "http://upstream.example"
	m, srv := upstreamStore(nil)
	st := proxySetting(ns, "upstream.example")
	st.Ingress.Resource.Namespace = ns

	require.NoError(t, m.Check(st, nil))
	assert.Equal(t, 1, srv.proxies[target].closed)
	assert.False(t, loadedNs(m, ns))

	bad := badRule(&edgepb.ManagedSetting{Setting: proto.CloneOf(st)})
	require.Error(t, m.Check(bad.GetSetting(), nil))
	assert.Equal(t, 1, srv.proxies[target].closed)

	m.load("", st)
	before := runs(m, ns)

	require.NoError(t, m.Check(st, nil))
	assert.Same(t, before, runs(m, ns))
	assert.Zero(t, srv.proxies[target].closed, "the one serving")
}
