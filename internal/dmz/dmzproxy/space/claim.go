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

package space

import (
	"fmt"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
)

// claim namespace ns and its custom domain for resource id, logging why
// it cannot: neither is set, the domain is under SZ_EDGE_DOMAIN, or
// another resource holds one of them; st then waits for it (loadWaiting).
func (r *Registry) claim(id, ns string, st *edgepb.Setting) bool {
	res := st.GetIngress().GetResource()
	if err := r.checkNames(res); err != nil {
		r.unserved.Fail(id, err.Error())
		logNotLoaded(id, err.Error())

		return false
	}

	if owner, ok := r.claimNamespace(id, ns, st); !ok {
		r.outheld(id, ns, owner, st)

		return false
	}

	domain := res.GetDomain()
	if holder, ok := r.claimDomain(domain, ns); !ok {
		reason := fmt.Sprintf("domain %q is held by namespace %q", domain,
			holder)
		r.unserved.Wait(id, reason, st)
		logNotLoaded(id, reason)

		return false
	}

	return true
}

// logNotLoaded logs reason, why the setting of id claims no namespace.
func logNotLoaded(id, reason string) {
	szlog.Errorf("edge: setting of %q not loaded: %s", id, reason)
}

// outranks reports whether s, the setting of id, takes namespace ns from
// its holder: the one of the higher source does, but centraldata takes none
// from another tenant, and gives it back.
func (r *Registry) outranks(id, ns string, s *edgepb.Setting,
	holder string) bool {
	source, other := r.src.Of(id, ns), r.src.Of(holder, ns)

	switch {
	case source == other:
		return false
	case source == sources.Central:
		return !r.src.ForeignLower(ns, s)
	case other == sources.Central:
		lowerId, lower := r.src.Lower(ns)
		tenant := r.src.CentralSetting(holder).GetMetadata().GetTenantId()

		return lowerId == id && sources.Foreign(tenant, lower)
	default:
		return source > other
	}
}

// claimNamespace claims ns for s, the setting of id, from its holder too
// when s outranks it. It returns the holder, and whether it is id.
func (r *Registry) claimNamespace(id, ns string, s *edgepb.Setting,
) (string, bool) {
	holder, held := r.owners.Holder(ns)
	if held && holder != id && r.outranks(id, ns, s, holder) {
		if r.src.Of(holder, ns) == sources.Central {
			// of another tenant: nothing of it stays, even if s does not
			// build
			r.unload(holder, ns)
			r.outheld(holder, ns, id, r.src.CentralSetting(holder))
		}

		r.owners.Take(ns, id)
	}

	return r.owners.Claim(ns, id)
}

// outheld keeps st, the setting of id, waiting for its namespace ns, and
// tells that owner holds it: as it should, for one of a higher source.
func (r *Registry) outheld(id, ns, owner string, st *edgepb.Setting) {
	if source := r.src.Of(owner, ns); source > r.src.Of(id, ns) {
		r.unserved.Wait(id, "", st)
		szlog.Infof("edge: %s is served from %s, not from the setting of %q",
			ns, sources.Name(source), id)

		return
	}

	reason := fmt.Sprintf("namespace %q is held by %s", ns, owner)
	r.unserved.Wait(id, reason, st)
	logNotLoaded(id, reason)
}

// loadWaiting loads the settings refused on a namespace or a custom domain
// no other resource holds any more, or on a quota that has room for them. It
// ends: each turn takes one out, and what load refuses again claimable does
// not accept.
func (r *Registry) loadWaiting() {
	for {
		id, s, ok := r.unserved.Take(r.claimable)
		if !ok {
			return
		}

		r.load(id, s)
	}
}

// claimable reports whether claim would give resource id the namespace and
// the custom domain of s, and its tenant has room for it.
func (r *Registry) claimable(id string, s *edgepb.Setting) bool {
	ns := sources.Namespace(s)
	if owner, held := r.owners.Holder(ns); held && owner != id &&
		!r.outranks(id, ns, s, owner) {
		return false
	}

	domain := s.GetIngress().GetResource().GetDomain()
	holder, held := r.hosts.Holder(domain)

	return (!held || holder == ns) && r.admitted(ns, s)
}

// claimDomain gives the custom domain to namespace ns, unless another one
// holds it: it returns the holder. A holder waiting for another domain
// gives it up, or two resources exchanging theirs would wait for each
// other.
func (r *Registry) claimDomain(domain, ns string) (string, bool) {
	holder, ok := r.hosts.Claim(domain, ns)
	if ok {
		return holder, true
	}

	owner, _ := r.owners.Holder(holder)
	next := r.unserved.Waiting(owner)
	if next == nil || sources.Namespace(next) != holder ||
		next.GetIngress().GetResource().GetDomain() == domain {
		return holder, false
	}

	r.hosts.Release(domain, holder)

	return r.hosts.Claim(domain, ns)
}

// admitted reports whether the tenant of s, the setting of namespace ns, has
// room for it.
func (r *Registry) admitted(ns string, s *edgepb.Setting) bool {
	running, _ := r.Space(ns)
	_, err := r.tenants.Admit(running.setting(), s)

	return err == nil
}

// keepDomain releases the custom domain of st, a setting of ns not
// swapped in, unless the setting ns runs has it.
func (r *Registry) keepDomain(ns string, st *edgepb.Setting) {
	domain := st.GetIngress().GetResource().GetDomain()
	running, _ := r.Space(ns)
	if domain == running.Resource().GetDomain() {
		return
	}

	r.hosts.Release(domain, ns)
}
