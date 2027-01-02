// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package memory

import (
	"fmt"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
)

// claim namespace ns and its custom domain for resource id, logging why
// it cannot: neither is set, the domain is under SZ_EDGE_DOMAIN, or
// another resource holds one of them; st then waits for it (loadWaiting).
func (m *Memory) claim(id, ns string, st *edgepb.Setting) bool {
	res := st.GetIngress().GetResource()
	if err := m.checkNames(res); err != nil {
		m.fail(id, err.Error())

		return false
	}

	if owner, ok := m.claimNamespace(id, ns, st); !ok {
		m.outheld(id, ns, owner)
		m.waiting.Add(id, st)

		return false
	}

	domain := res.GetDomain()
	if holder, ok := m.claimDomain(domain, ns); !ok {
		m.fail(id, fmt.Sprintf("domain %q is held by namespace %q",
			domain, holder))
		m.waiting.Add(id, st)

		return false
	}

	return true
}

// outranks reports whether s, the setting of id, takes namespace ns from
// its holder: the one of the higher source does, but centraldata takes none
// from another tenant, and gives it back.
func (m *Memory) outranks(id, ns string, s *edgepb.Setting,
	holder string) bool {
	source, other := m.src.Of(id, ns), m.src.Of(holder, ns)

	switch {
	case source == other:
		return false
	case source == sources.Central:
		return !m.src.ForeignLower(ns, s)
	case other == sources.Central:
		lowerId, lower := m.src.Lower(ns)
		tenant := m.src.CentralSetting(holder).GetMetadata().GetTenantId()

		return lowerId == id && sources.Foreign(tenant, lower)
	default:
		return source > other
	}
}

// claimNamespace claims ns for s, the setting of id, from its holder too
// when s outranks it. It returns the holder, and whether it is id.
func (m *Memory) claimNamespace(id, ns string, s *edgepb.Setting,
) (string, bool) {
	holder, held := m.owners.Holder(ns)
	if held && holder != id && m.outranks(id, ns, s, holder) {
		if m.src.Of(holder, ns) == sources.Central {
			// of another tenant: nothing of it stays, even if s does not
			// build
			m.unload(holder, ns)
			m.waiting.Add(holder, m.src.CentralSetting(holder))
			m.outheld(holder, ns, id)
		}

		m.owners.Take(ns, id)
	}

	return m.owners.Claim(ns, id)
}

// outheld tells that owner holds the namespace ns of the setting of id: as
// it should, for one of a higher source.
func (m *Memory) outheld(id, ns, owner string) {
	if source := m.src.Of(owner, ns); source > m.src.Of(id, ns) {
		szlog.Infof("edge: %s is served from %s, not from the setting of %q",
			ns, sources.Name(source), id)

		return
	}

	m.fail(id, fmt.Sprintf("namespace %q is held by %s", ns, owner))
}

// loadWaiting loads the settings refused on a namespace or a custom domain
// no other resource holds any more, or on a quota that has room for them. It
// ends: each turn takes one out, and what load refuses again claimable does
// not accept.
func (m *Memory) loadWaiting() {
	for {
		id, s, ok := m.waiting.Take(m.claimable)
		if !ok {
			return
		}

		m.load(id, s)
	}
}

// claimable reports whether claim would give resource id the namespace and
// the custom domain of s, and its tenant has room for it.
func (m *Memory) claimable(id string, s *edgepb.Setting) bool {
	ns := sources.Namespace(s)
	if owner, held := m.owners.Holder(ns); held && owner != id &&
		!m.outranks(id, ns, s, owner) {
		return false
	}

	domain := s.GetIngress().GetResource().GetDomain()
	holder, held := m.hosts.Holder(domain)

	return (!held || holder == ns) && m.admitted(ns, s)
}

// claimDomain gives the custom domain to namespace ns, unless another one
// holds it: it returns the holder. A holder waiting for another domain
// gives it up, or two resources exchanging theirs would wait for each
// other.
func (m *Memory) claimDomain(domain, ns string) (string, bool) {
	holder, ok := m.hosts.Claim(domain, ns)
	if ok {
		return holder, true
	}

	owner, _ := m.owners.Holder(holder)
	next := m.waiting.Of(owner)
	if next == nil || sources.Namespace(next) != holder ||
		next.GetIngress().GetResource().GetDomain() == domain {
		return holder, false
	}

	m.hosts.Release(domain, holder)

	return m.hosts.Claim(domain, ns)
}

// admitted reports whether the tenant of s, the setting of namespace ns, has
// room for it.
func (m *Memory) admitted(ns string, s *edgepb.Setting) bool {
	running, _ := m.Space(ns)
	_, err := m.tenants.Admit(settingOf(running), s)

	return err == nil
}

// keepDomain releases the custom domain of st, a setting of ns not
// swapped in, unless the setting ns runs has it.
func (m *Memory) keepDomain(ns string, st *edgepb.Setting) {
	domain := st.GetIngress().GetResource().GetDomain()
	running, _ := m.Space(ns)
	if domain == running.Resource().GetDomain() {
		return
	}

	m.hosts.Release(domain, ns)
}
