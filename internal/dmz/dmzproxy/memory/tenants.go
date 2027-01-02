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
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
)

// tenants the ones with a Space on this edge, by key, and what their settings
// take of it together. The requests do not read it: applyMu guards it.
type tenants struct {
	limits space.Limits
	byKey  map[string]*usage
}

// usage what a tenant runs on this edge.
type usage struct {
	tenant *space.Tenant
	spaces int
	size   space.Size
}

func newTenants(limits space.Limits) *tenants {
	return &tenants{limits: limits, byKey: make(map[string]*usage)}
}

// admit returns the tenant of st, a setting to run in place of running, nil
// for none. It fails with ErrQuota when the settings of the tenant would take
// more than they may with st. It changes nothing.
func (t *tenants) admit(running *space.Space, st *edgepb.Setting,
) (*space.Tenant, error) {
	key, size := space.TenantKey(st), space.SizeOf(st)

	u, ok := t.byKey[key]
	if !ok {
		return space.NewTenant(key, t.limits), size.Check(t.limits.Size)
	}

	held := u.size
	if running != nil && running.Tenant == u.tenant {
		held = held.Sub(space.SizeOf(running.Setting))
	}

	return u.tenant, held.Add(size).Check(t.limits.Size)
}

// enter counts s, which its namespace runs from now on.
func (t *tenants) enter(s *space.Space) {
	u, ok := t.byKey[s.Tenant.Key()]
	if !ok {
		u = &usage{tenant: s.Tenant}
		t.byKey[s.Tenant.Key()] = u
	}

	u.spaces++
	u.size = u.size.Add(space.SizeOf(s.Setting))
}

// leave counts s, which its namespace runs no more, out, and reports whether
// it was the last one of its tenant.
func (t *tenants) leave(s *space.Space) bool {
	u, ok := t.byKey[s.Tenant.Key()]
	if !ok {
		return false
	}

	u.spaces--
	u.size = u.size.Sub(space.SizeOf(s.Setting))
	if u.spaces > 0 {
		return false
	}

	delete(t.byKey, s.Tenant.Key())

	return true
}

// leaveTenant counts s, which its namespace runs no more, out of its tenant;
// nil for none. The cached responses of a tenant go with its last Space. One
// that a request still running on s adds afterwards is served to no other
// tenant, and ages out.
func (m *Memory) leaveTenant(s *space.Space) {
	if s != nil && m.tenants.leave(s) {
		m.cdnCache.Drop(s.Tenant.Key())
	}
}

// admitted reports whether the tenant of s, the setting of namespace ns, has
// room for it.
func (m *Memory) admitted(ns string, s *edgepb.Setting) bool {
	running, _ := m.Space(ns)
	_, err := m.tenants.admit(running, s)

	return err == nil
}

// foreign reports whether lower, a setting of szctl or the file, is of
// another tenant than tenant, the one of a resource of centraldata: that
// resource gets neither its namespace nor what it holds. The database does
// not know the namespaces of these settings, so it cannot refuse them. A
// setting without a tenant of its own belongs to none.
func foreign(tenant string, lower *edgepb.Setting) bool {
	held := lower.GetMetadata().GetTenantId()

	return space.OwnTenant(held) && held != tenant
}

// foreignLower reports whether the namespace ns of s, a setting of
// centraldata, is the one of a lower setting of another tenant.
func (m *Memory) foreignLower(ns string, s *edgepb.Setting) bool {
	_, lower := m.lowerSetting(ns)

	return foreign(s.GetMetadata().GetTenantId(), lower)
}

// centralSetting the setting in force of centraldata for resource id.
func (m *Memory) centralSetting(id string) *edgepb.Setting {
	s, _ := m.src.central.Load(id)

	return m.src.centralRefusals.current(id, s)
}

// outranks reports whether s, the setting of id, takes namespace ns from
// its holder: the one of the higher source does, but centraldata takes none
// from another tenant, and gives it back.
func (m *Memory) outranks(id, ns string, s *edgepb.Setting,
	holder string) bool {
	source, other := m.sourceOf(id, ns), m.sourceOf(holder, ns)

	switch {
	case source == other:
		return false
	case source == _sourceCentral:
		return !m.foreignLower(ns, s)
	case other == _sourceCentral:
		lowerId, lower := m.lowerSetting(ns)
		tenant := m.centralSetting(holder).GetMetadata().GetTenantId()

		return lowerId == id && foreign(tenant, lower)
	default:
		return source > other
	}
}

// claimNamespace claims ns for s, the setting of id, from its holder too
// when s outranks it. It returns the holder, and whether it is id.
func (m *Memory) claimNamespace(id, ns string, s *edgepb.Setting,
) (string, bool) {
	holder, held := m.owners.holder(ns)
	if held && holder != id && m.outranks(id, ns, s, holder) {
		if m.sourceOf(holder, ns) == _sourceCentral {
			// of another tenant: nothing of it stays, even if s does not
			// build
			m.unload(holder, ns)
			m.waiting.add(holder, m.centralSetting(holder))
			m.outheld(holder, ns, id)
		}

		m.owners.take(ns, id)
	}

	return m.owners.claim(ns, id)
}
