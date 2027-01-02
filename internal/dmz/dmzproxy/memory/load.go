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
	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"google.golang.org/protobuf/proto"
)

// load normalizes a copy of s and puts the Space built from it in place of
// the one of its namespace, unless another resource holds the namespace or
// its custom domain. When a part of it does not build, or its tenant has no
// room for it, the namespace keeps the Space it runs, or is not served if it
// runs none.
func (m *Memory) load(id string, s *edgepb.Setting) {
	m.waiting.Drop(id)
	m.failures.Delete(id)

	st, _ := proto.Clone(s).(*edgepb.Setting)
	normalize.NormalizeEdgeSetting(st)

	ns := st.GetIngress().GetResource().GetNamespace()
	if !m.claim(id, ns, st) {
		return
	}

	running, _ := m.Space(ns)

	owner, err := m.tenants.Admit(settingOf(running), st)
	if err != nil {
		// loaded once its tenant takes less (loadWaiting)
		m.waiting.Add(id, st)
		m.rejectLoad(id, ns, st, err)

		return
	}

	next, err := m.builder.Build(running, owner, st)
	if err != nil {
		m.rejectLoad(id, ns, st, err)
		return
	}

	m.swap(ns, running, next)
}

// fail logs reason, why the setting of owner id is not loaded, and keeps it
// for Catalog.
func (m *Memory) fail(id, reason string) {
	m.failures.Store(id, reason)
	szlog.Errorf("edge: setting of %q not loaded: %s", id, reason)
}

// unload removes the Space of namespace ns if resource id holds it, and
// reports whether it did.
func (m *Memory) unload(id, ns string) bool {
	if !m.owners.Release(ns, id) {
		return false
	}

	running, _ := m.Space(ns)
	m.hosts.Release(running.Resource().GetDomain(), ns)
	m.spaces.Delete(ns)
	running.Release(nil)
	m.leaveTenant(running)

	return true
}

// swap puts next in place of running, the Space of namespace ns, nil for
// none. The requests in flight end on the one they started on.
func (m *Memory) swap(ns string, running, next *space.Space) {
	domain := next.Resource().GetDomain()
	if prev := running.Resource().GetDomain(); prev != domain {
		m.hosts.Release(prev, ns)
	}

	m.tenants.Enter(next.Tenant, next.Setting)
	next.Start()
	m.spaces.Store(ns, next)
	running.Release(next)
	m.leaveTenant(running)

	if next.WAF != nil {
		szlog.Infof("edge: WAF initialized successfully, ns=%s", ns)
	}
}

// rejectLoad logs why st, the setting of namespace ns of resource id, was not
// loaded: the namespace keeps the setting it runs, if any, with its custom
// domain, else it is not served.
func (m *Memory) rejectLoad(id, ns string, st *edgepb.Setting, err error) {
	m.keepDomain(ns, st)
	m.failures.Store(id, err.Error())

	if _, ok := m.Space(ns); ok {
		szlog.Errorf("edge: setting of %s for %q rejected, the previous "+
			"one stays: %v", id, ns, err)

		return
	}

	szlog.Errorf("edge: setting of %s for %q rejected, %q is not served: "+
		"%v", id, ns, ns, err)
}

// leaveTenant counts s, which its namespace runs no more, out of its tenant;
// nil for none. The cached responses of a tenant go with its last Space. One
// that a request still running on s adds afterwards is served to no other
// tenant, and ages out.
func (m *Memory) leaveTenant(s *space.Space) {
	if s != nil && m.tenants.Leave(s.Tenant, s.Setting) {
		m.cdnCache.Drop(s.Tenant.Key())
	}
}
