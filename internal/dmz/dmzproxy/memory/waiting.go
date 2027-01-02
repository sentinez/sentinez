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
	"maps"
	"slices"
	"sync"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// waiting the settings refused because another resource holds their
// namespace or custom domain, or because their tenant has no room for them:
// nothing sends them again once it is released, the synced maps skipping a
// value they hold.
type waiting struct {
	mu   sync.Mutex
	byId map[string]*edgepb.Setting
}

func newWaiting() *waiting {
	return &waiting{byId: make(map[string]*edgepb.Setting)}
}

// add keeps s, the setting of resource id, in place of the one id has.
func (w *waiting) add(id string, s *edgepb.Setting) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.byId[id] = s
}

// drop forgets the setting of resource id.
func (w *waiting) drop(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.byId, id)
}

// of the setting resource id waits for, nil for none.
func (w *waiting) of(id string) *edgepb.Setting {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.byId[id]
}

// take removes and returns the first setting, by resource id, that free
// accepts.
func (w *waiting) take(free func(id string, s *edgepb.Setting) bool,
) (string, *edgepb.Setting, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	for _, id := range slices.Sorted(maps.Keys(w.byId)) {
		if s := w.byId[id]; free(id, s) {
			delete(w.byId, id)
			return id, s, true
		}
	}

	return "", nil, false
}

// loadWaiting loads the settings refused on a namespace or a custom domain
// no other resource holds any more, or on a quota that has room for them. It
// ends: each turn takes one out, and what load refuses again claimable does
// not accept.
func (m *Memory) loadWaiting() {
	for {
		id, s, ok := m.waiting.take(m.claimable)
		if !ok {
			return
		}

		m.load(id, s)
	}
}

// claimable reports whether claim would give resource id the namespace and
// the custom domain of s, and its tenant has room for it.
func (m *Memory) claimable(id string, s *edgepb.Setting) bool {
	ns := namespace(s)
	if owner, held := m.owners.holder(ns); held && owner != id &&
		!m.outranks(id, ns, s, owner) {
		return false
	}

	domain := s.GetIngress().GetResource().GetDomain()
	holder, held := m.hosts.byDomain.holder(domain)

	return (!held || holder == ns) && m.admitted(ns, s)
}

// claimDomain gives the custom domain to namespace ns, unless another one
// holds it: it returns the holder. A holder waiting for another domain
// gives it up, or two resources exchanging theirs would wait for each
// other.
func (m *Memory) claimDomain(domain, ns string) (string, bool) {
	holder, ok := m.hosts.claim(domain, ns)
	if ok {
		return holder, true
	}

	owner, _ := m.owners.holder(holder)
	next := m.waiting.of(owner)
	if next == nil || namespace(next) != holder ||
		next.GetIngress().GetResource().GetDomain() == domain {
		return holder, false
	}

	m.hosts.release(domain, holder)

	return m.hosts.claim(domain, ns)
}
