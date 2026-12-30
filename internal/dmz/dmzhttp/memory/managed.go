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
	"strings"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

const (
	// _managedMap names the synced map of the settings of szctl, by
	// resource id: only the leader of the zone follows their store and
	// writes it (ReplaceManaged), every edge loads it.
	_managedMap = "sentinez.dmz.edge.managed"
	// _ctlOwner prefixes the resource id a setting of szctl holds its
	// namespace as: centraldata holds the ones of the same resource by
	// the id alone, and neither may unload the other.
	_ctlOwner = "ctl:"
)

// managedSync holds the settings of szctl, by resource id.
type managedSync = cluster.SyncMap[edgepb.ManagedSetting,
	*edgepb.ManagedSetting]

func newManagedSync(c *cluster.Cluster) *managedSync {
	return cluster.NewSyncMap[edgepb.ManagedSetting](c, _managedMap)
}

// Store the store of the settings of szctl.
func (m *Memory) Store() settingstore.Store {
	if m == nil {
		return nil
	}

	return m.src.store
}

// Ready is closed once the settings of the cluster are loaded.
func (m *Memory) Ready() <-chan struct{} {
	return m.ready
}

// ReplaceManaged makes settings, all those of the store, the ones of the
// cluster, until ctx ends. Called again unchanged, it puts back what a
// deposed leader wrote since: the map keeps the last write.
func (m *Memory) ReplaceManaged(ctx context.Context,
	settings []*edgepb.ManagedSetting) {
	ctx, cancel := context.WithTimeout(ctx, _centralWriteTimeout)
	defer cancel()

	live := make(map[string]struct{}, len(settings))
	for _, s := range settings {
		live[managedId(s)] = struct{}{}
		m.storeManaged(ctx, s)
	}

	var gone []string
	m.src.managed.Range(func(id string, _ *edgepb.ManagedSetting) bool {
		if _, ok := live[id]; !ok {
			gone = append(gone, id)
		}

		return true
	})

	for _, id := range gone {
		if ctx.Err() != nil {
			return
		}

		if err := m.src.managed.Delete(ctx, id); err != nil {
			szlog.Warnf("edge: setting of szctl %s: %v", id, err)
		}
	}
}

// SeedManaged loads the settings the cluster lacks, or holds older, on an
// edge that starts: it does not serve the ones of proxy.yaml in their place
// until the zone has a leader.
func (m *Memory) SeedManaged(ctx context.Context,
	settings []*edgepb.ManagedSetting) {
	for _, s := range settings {
		cur, _ := m.src.managed.Load(managedId(s))
		if cur.GetRevision() < s.GetRevision() {
			m.storeManaged(ctx, s)
		}
	}
}

func (m *Memory) storeManaged(ctx context.Context,
	s *edgepb.ManagedSetting) {
	if ctx.Err() != nil {
		return
	}

	if err := m.src.managed.Store(ctx, managedId(s), s); err != nil {
		szlog.Warnf("edge: setting of szctl %s: %v", managedId(s), err)
	}
}

func managedId(s *edgepb.ManagedSetting) string {
	return s.GetSetting().GetIngress().GetResource().GetId()
}

// watchManaged rebuilds the stores on each change of the settings of szctl.
func (m *Memory) watchManaged() {
	apply := m.src.managedRefusals.gate(m.applyManaged)

	m.src.managed.OnChange(
		func(id string, prev, next *edgepb.ManagedSetting) {
			apply(id, prev.GetSetting(), next.GetSetting())
		})
}

// applyManaged rebuilds the stores of the setting of szctl for resource id:
// it outranks the setting of the file that holds the namespace, never the
// one of centraldata.
func (m *Memory) applyManaged(id string, prev, next *edgepb.Setting) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	defer m.loadWaiting()

	owner := _ctlOwner + id
	m.waiting.drop(owner)
	m.failures.Delete(owner)
	if ns := m.unloadMoved(owner, prev, next); ns != "" {
		m.restore(ns)
	}

	if next == nil {
		return
	}

	ns := namespace(next)
	holder, held := m.owners.holder(ns)
	if held && m.sourceOf(holder, ns) == _sourceCentral {
		// loaded once centraldata releases the namespace (restore)
		return
	}

	if held && m.sourceOf(holder, ns) == _sourceFile {
		m.owners.take(ns, owner)
	}

	m.load(owner, next)
}

// managedSetting the setting of szctl that holds namespace ns, and its
// owner; nil for none.
func (m *Memory) managedSetting(ns string) (string, *edgepb.Setting) {
	var (
		holder string
		held   *edgepb.Setting
	)
	m.src.managed.Range(func(id string, s *edgepb.ManagedSetting) bool {
		st := m.src.managedRefusals.current(id, s.GetSetting())
		if st == nil || namespace(st) != ns {
			return true
		}

		holder, held = _ctlOwner+id, st

		return false
	})

	return holder, held
}

const (
	_sourceFile    = edgepb.SettingSource_SETTING_SOURCE_FILE
	_sourceCtl     = edgepb.SettingSource_SETTING_SOURCE_CTL
	_sourceCentral = edgepb.SettingSource_SETTING_SOURCE_CENTRALDATA
)

// sourceOf the source of the setting owner holds namespace ns with.
func (m *Memory) sourceOf(owner, ns string) edgepb.SettingSource {
	if strings.HasPrefix(owner, _ctlOwner) {
		return _sourceCtl
	}

	// a tenant id names a setting of the file
	s, ok := m.src.central.Load(owner)
	s = m.src.centralRefusals.current(owner, s)
	if ok && s != nil && namespace(s) == ns {
		return _sourceCentral
	}

	return _sourceFile
}
