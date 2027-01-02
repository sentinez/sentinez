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

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/tenant"
)

// Sync loads the settings of the cluster and shares local with it, then
// keeps the spaces in step: every setting a node stores, here
// or on another edge, is rebuilt here. A setting is synced by its
// metadata.tenant_id; one without, or with the default one, stays on
// this edge only. The settings of centraldata are loaded the same way,
// from the map the leader writes. maker makes the reverse proxies of the
// upstreams.
func (m *Memory) Sync(ctx context.Context, maker szhttp.ReverseMaker,
	local ...*edgepb.Setting,
) error {
	m.builder.Upstream.Reverse = maker
	m.watch()

	if err := m.src.Start(ctx); err != nil {
		return err
	}

	for _, s := range local {
		m.share(ctx, s)
	}
	m.readyOnce.Do(func() { close(m.ready) })

	return nil
}

// watch rebuilds the spaces on each change of the settings of the cluster.
func (m *Memory) watch() {
	m.src.Watch(sources.Hooks{
		File: m.applySetting, Ctl: m.applyManaged, Central: m.applyCentral,
	})
}

// share stores s in the synced map; the map skips a setting it holds
// unchanged, so a restart does not make every edge rebuild it.
func (m *Memory) share(ctx context.Context, s *edgepb.Setting) {
	id := s.GetMetadata().GetTenantId()
	if !tenant.IsOwn(id) {
		szlog.Warnf("edge: setting %q has no tenant id of its own, "+
			"not synced", sources.Namespace(s))
		m.LoadFile(s)

		return
	}

	if err := m.src.Synced.Store(ctx, id, s); err != nil {
		szlog.Errorf("edge: share setting %s: %v", id, err)
	}
}

// loadLocal loads s, a setting of this edge's file that is not synced.
func (m *Memory) loadLocal(s *edgepb.Setting) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	m.load("", s)
}

// applySetting rebuilds the Space of the setting of resource id when
// it changes: a removed or renamed namespace is unloaded first, and what
// the change releases goes to the settings waiting for it.
func (m *Memory) applySetting(id string, prev, next *edgepb.Setting) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	defer m.loadWaiting()

	m.waiting.Drop(id)
	m.failures.Delete(id)
	m.unloadMoved(id, prev, next)

	if next != nil {
		m.load(id, next)
	}
}

// applyCentral rebuilds the Space of the setting centraldata holds for
// resource id: like applySetting, but it outranks the setting of the
// file that holds the namespace, and gives the namespace back to it once
// centraldata releases it. The namespace of a setting of another tenant
// is not taken: next waits for it.
func (m *Memory) applyCentral(id string, prev, next *edgepb.Setting) {
	if szlog.Enabled(szlog.LevelDebug) {
		m.debugCentral(id, prev, next)
	}

	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	defer m.loadWaiting()

	m.waiting.Drop(id)
	m.failures.Delete(id)
	if ns, held := m.unloadMoved(id, prev, next); held {
		m.restore(ns)
	}

	if next == nil {
		return
	}

	ns := sources.Namespace(next)
	switch holder, held := m.owners.Holder(ns); {
	case !held:
		// load claims it
	case !m.src.ForeignLower(ns, next):
		m.owners.Take(ns, id)
	case holder == id:
		// it changed tenant
		m.unload(id, ns)
		m.restore(ns)
	}

	m.load(id, next)
	if holder, _ := m.owners.Holder(ns); holder == id {
		szlog.Infof("edge: resource %s loaded from centraldata (%s)", id, ns)
	}
}

// applyManaged rebuilds the Space of the setting of szctl for resource id:
// it outranks the setting of the file that holds the namespace, and the one
// of centraldata only when that is of another tenant.
func (m *Memory) applyManaged(id string, prev, next *edgepb.Setting) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	defer m.loadWaiting()

	owner := sources.CtlOwner(id)
	m.waiting.Drop(owner)
	m.failures.Delete(owner)
	// even if centraldata held it: the setting of the file may be of
	// another tenant
	if ns, _ := m.unloadMoved(owner, prev, next); ns != "" {
		m.restore(ns)
	}

	if next != nil {
		m.load(owner, next)
	}
}

// debugCentral logs a change of the map of centraldata and the node that
// wrote it: this edge when it leads, else the leader it synced it from.
func (m *Memory) debugCentral(id string, prev, next *edgepb.Setting) {
	op, ns := "updated", sources.Namespace(next)
	switch {
	case prev == nil:
		op = "added"
	case next == nil:
		op, ns = "removed", sources.Namespace(prev)
	}

	node, local := m.src.Central.Origin(id)
	if local {
		szlog.Debugf("edge: centraldata: %s resource %s (%s), written "+
			"here as the leader", op, id, ns)

		return
	}

	szlog.Debugf("edge: centraldata: %s resource %s (%s), synced from "+
		"the leader %s", op, id, ns, node)
}

// unloadMoved unloads the namespace of prev when next removes or renames
// it. It returns that namespace, "" for none, and whether id held it.
func (m *Memory) unloadMoved(id string, prev, next *edgepb.Setting,
) (string, bool) {
	if prev == nil {
		return "", false
	}

	old := sources.Namespace(prev)
	if next != nil && sources.Namespace(next) == old {
		return "", false
	}

	return old, m.unload(id, old)
}

// restore loads the setting centraldata, or szctl, left namespace ns to, if
// any: the one of szctl, else of the file.
func (m *Memory) restore(ns string) {
	id, s := m.src.Lower(ns)
	if s == nil {
		return
	}

	m.load(id, s)
	szlog.Infof("edge: %s loaded back from the setting %q", ns, id)
}
