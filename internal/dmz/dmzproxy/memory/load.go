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
	"crypto/tls"
	"errors"
	"fmt"
	"net/netip"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/defense/szcrypto/certs"
	"github.com/sentinez/defense/szscript"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rooms"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secratelimits"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrulesets"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/settings"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/trafficrules"
	"google.golang.org/protobuf/proto"
)

// stores the stores of one namespace that can fail to build, built from
// its setting before any of them is swapped in: a namespace never runs
// some stores of a setting and some of the one before, or a setting with
// a store missing.
type stores struct {
	proxies  proxySet
	secrules []secrules.Entry
	scripts  []*szscript.Program
	limiters []secratelimits.Entry
	// ranges the IP ranges the secrules block in the TLS handshake
	ranges []netip.Prefix
	// classical whether the secrules block the clients without a
	// post-quantum key exchange there
	classical bool
	waf       coraza.WAF
	cert      *tls.Certificate
	// rooms the waiting rooms, by priority
	rooms []rooms.Config
	// traffic the traffic rule chain
	traffic []trafficrules.Entry
}

// load normalizes a copy of s and rebuilds the stores of its namespace,
// unless another resource holds the namespace or its custom domain. Every
// store is built before any is swapped in: when one fails the namespace
// keeps the setting it runs, or is not served if it runs none.
func (m *Memory) load(id string, s *edgepb.Setting) {
	m.waiting.drop(id)
	m.failures.Delete(id)

	st, _ := proto.Clone(s).(*edgepb.Setting)
	normalize.NormalizeEdgeSetting(st)

	// the stores key st by it too
	ns := st.GetIngress().GetResource().GetNamespace()
	if !m.claim(id, ns, st) {
		return
	}

	b, err := m.build(ns, st)
	if err != nil {
		m.rejectLoad(id, ns, err)
		m.keepDomain(ns, st)

		return
	}

	m.swap(ns, st, b)
}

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
		m.waiting.add(id, st)

		return false
	}

	domain := res.GetDomain()
	if holder, ok := m.claimDomain(domain, ns); !ok {
		m.fail(id, fmt.Sprintf("domain %q is held by namespace %q",
			domain, holder))
		m.waiting.add(id, st)

		return false
	}

	return true
}

// outheld tells that owner holds the namespace ns of the setting of id: as
// it should, for one of a higher source.
func (m *Memory) outheld(id, ns, owner string) {
	if source := m.sourceOf(owner, ns); source > m.sourceOf(id, ns) {
		szlog.Infof("edge: %s is served from %s, not from the setting of %q",
			ns, sourceName(source), id)

		return
	}

	m.fail(id, fmt.Sprintf("namespace %q is held by %s", ns, owner))
}

// fail logs reason, why the setting of owner id is not loaded, and keeps it
// for Catalog.
func (m *Memory) fail(id, reason string) {
	m.failures.Store(id, reason)
	szlog.Errorf("edge: setting of %q not loaded: %s", id, reason)
}

// keepDomain releases the custom domain of st, a setting of ns not
// swapped in, unless the setting ns runs has it.
func (m *Memory) keepDomain(ns string, st *edgepb.Setting) {
	domain := st.GetIngress().GetResource().GetDomain()
	if domain == runningDomain(m.setting, ns) {
		return
	}

	m.hosts.release(domain, ns)
}

// dropDomain releases the custom domain and its certificate, if namespace
// ns holds it.
func (m *Memory) dropDomain(domain, ns string) {
	if m.hosts.release(domain, ns) {
		m.swapCertificate(domain, nil)
	}
}

// runningDomain the custom domain of the setting namespace ns runs.
func runningDomain(s *settings.Setting, ns string) string {
	st, err := s.Load(ns)
	if err != nil {
		return ""
	}

	return st.GetIngress().GetResource().GetDomain()
}

// unload removes namespace from the stores if resource id holds it, and
// reports whether it did.
func (m *Memory) unload(id, ns string) bool {
	if !m.owners.release(ns, id) {
		return false
	}

	m.dropDomain(runningDomain(m.setting, ns), ns)
	m.setting.Delete(ns)
	m.route.Delete(ns)
	m.proxy.swap(ns, proxySet{})
	m.cdnRules.Delete(ns)
	m.secRule.Delete(ns)
	m.scripts.Delete(ns)
	m.limiter.Delete(ns)
	m.blocklist.UnblockClients(ns)
	m.blocklist.StoreRanges(ns, nil)
	m.blocklist.StoreClassical(ns, false)
	m.rulesets.Delete(ns)
	m.rooms.Delete(ns)
	m.traffic.Delete(ns)

	return true
}

// build the stores of st, the setting of namespace ns, storing nothing:
// the error joins the one of every store that fails.
func (m *Memory) build(ns string, st *edgepb.Setting) (*stores, error) {
	var (
		b                            stores
		errProxy, errRule, errScript error
		errLimiter, errWAF, errCert  error
		errRoom, errTraffic          error
	)

	b.proxies, errProxy = m.buildProxies(st)
	b.secrules, errRule = secrules.Build(secRules(st))
	b.ranges = secrules.BlockedPrefixes(b.secrules)
	b.classical = secrules.BlocksClassical(b.secrules)
	b.scripts, errScript = m.scripts.Build(ns, st.GetScripting().GetScripts())
	b.limiters, errLimiter = m.buildLimiters(ns, st)
	b.waf, errWAF = buildRulesets(st)
	b.cert, errCert = m.certificateOf(ns, st)
	b.rooms, errRoom = buildRooms(st)
	b.traffic, errTraffic = trafficrules.Build(
		st.GetDelivery().GetTrafficRules())

	err := errors.Join(errProxy, errRule, errScript, errLimiter, errWAF,
		errCert, errRoom, errTraffic)
	if err != nil {
		// not swapped in: the proxies it holds are released
		m.proxy.pool.release(b.proxies.held)
		return nil, err
	}

	return &b, nil
}

// certificateOf the certificate st, the setting of namespace ns, is loaded
// with: none, logged, when no server certificate of st is valid now. That
// takes time alone, and must not keep the changes of ns, its block rules
// included, off the edge.
func (m *Memory) certificateOf(ns string, st *edgepb.Setting,
) (*tls.Certificate, error) {
	cert, err := m.buildCertificate(st)
	if errors.Is(err, certs.ErrNoValidCertificate) {
		szlog.Errorf("edge: %q is loaded without the certificate of its "+
			"custom domain: %v", ns, err)

		return nil, nil
	}

	return cert, err
}

// swap puts st and the stores b built from it in place of the ones of
// namespace ns. The setting goes last: the domain stage serves a new
// namespace only once all its stores are in.
func (m *Memory) swap(ns string, st *edgepb.Setting, b *stores) {
	domain := st.GetIngress().GetResource().GetDomain()
	if prev := runningDomain(m.setting, ns); prev != domain {
		m.dropDomain(prev, ns)
	}

	m.route.Store(st.GetIngress().GetResource())
	m.cdnRules.Store(ns, st.GetDelivery())
	m.proxy.swap(ns, b.proxies)
	m.secRule.Swap(ns, b.secrules)
	m.blocklist.StoreRanges(ns, b.ranges)
	m.blocklist.StoreClassical(ns, b.classical)
	m.scripts.Swap(ns, b.scripts)
	m.storeLimiters(ns, b.limiters)
	m.rulesets.Swap(ns, b.waf)
	m.swapCertificate(domain, b.cert)
	m.rooms.Swap(ns, b.rooms)
	m.traffic.Swap(ns, b.traffic)
	m.setting.Store(st)
}

// rejectLoad logs why the setting of namespace ns of resource id was not
// loaded: the namespace keeps the setting it runs, if any, else it is not
// served.
func (m *Memory) rejectLoad(id, ns string, err error) {
	m.failures.Store(id, err.Error())

	if _, errPrev := m.setting.Load(ns); errPrev == nil {
		szlog.Errorf("edge: setting of %s for %q rejected, the previous "+
			"one stays: %v", id, ns, err)

		return
	}

	szlog.Errorf("edge: setting of %s for %q rejected, %q is not served: "+
		"%v", id, ns, ns, err)
}

// buildRulesets the WAF of s, stored nowhere; nil when it runs no CRS.
func buildRulesets(s *edgepb.Setting) (coraza.WAF, error) {
	waf, err := secrulesets.Build(s.GetSecurity().GetRuleset())
	if err != nil {
		return nil, fmt.Errorf("rulesets: init coraza waf: %w", err)
	}

	return waf, nil
}

// secRules the rules of the secrules of s.
func secRules(s *edgepb.Setting) []*secpb.SecRule {
	return s.GetSecurity().GetSecrules()
}
