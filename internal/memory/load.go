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

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/sznormalize"
	"github.com/sentinez/scripting"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	"github.com/sentinez/sentinez/internal/memory/secratelimits"
	"github.com/sentinez/sentinez/internal/memory/secrules"
	"github.com/sentinez/sentinez/internal/memory/secrulesets"
	"google.golang.org/protobuf/proto"
)

// stores the stores of one namespace that can fail to build, built from
// its setting before any of them is swapped in: a namespace never runs
// some stores of a setting and some of the one before, or a setting with
// a store missing.
type stores struct {
	proxies  proxySet
	secrules []secrules.Entry
	scripts  []*scripting.Program
	limiters []secratelimits.Entry
	waf      coraza.WAF
	cert     *tls.Certificate
}

// load normalizes a copy of s and rebuilds the stores of its namespace,
// unless another resource holds the namespace. Every store is built
// before any is swapped in: when one fails the namespace keeps the
// setting it runs, or is not served if it runs none.
func (m *Memory) load(id string, s *edgepb.Setting) {
	st, _ := proto.Clone(s).(*edgepb.Setting)
	sznormalize.NormalizeEdgeSetting(st)

	// the stores key st by it too
	ns := st.GetIngress().GetResource().GetDomain()
	if ns == "" {
		szlog.Errorf("edge: setting of %s has no "+
			"ingress.resource.domain, not loaded", id)

		return
	}

	if owner, ok := m.owners.claim(ns, id); !ok {
		szlog.Errorf("edge: namespace %q of %s is held by %s",
			ns, id, owner)

		return
	}

	b, err := m.build(ns, st)
	if err != nil {
		m.rejectLoad(id, ns, err)
		return
	}

	m.swap(ns, st, b)
}

// unload removes namespace from the stores if resource id holds it, and
// reports whether it did.
func (m *Memory) unload(id, ns string) bool {
	if !m.owners.release(ns, id) {
		return false
	}

	m.setting.Delete(ns)
	m.route.Delete(ns)
	m.proxy.swap(ns, proxySet{})
	m.cdnRules.Delete(ns)
	m.secRule.Delete(ns)
	m.scripts.Delete(ns)
	m.limiter.Delete(ns)
	m.rulesets.Delete(ns)
	m.swapCertificate(ns, nil)

	return true
}

// build the stores of st, the setting of namespace ns, storing nothing:
// the error joins the one of every store that fails.
func (m *Memory) build(ns string, st *edgepb.Setting) (*stores, error) {
	var (
		b                            stores
		errProxy, errRule, errScript error
		errLimiter, errWAF, errCert  error
	)

	b.proxies, errProxy = m.buildProxies(st)
	b.secrules, errRule = secrules.Build(secRules(st))
	b.scripts, errScript = m.scripts.Build(ns, st.GetScripting().GetScripts())
	b.limiters, errLimiter = m.buildLimiters(ns, st)
	b.waf, errWAF = buildRulesets(st)
	b.cert, errCert = m.buildCertificate(ns, st)

	err := errors.Join(errProxy, errRule, errScript, errLimiter, errWAF,
		errCert)
	if err != nil {
		// not swapped in: the proxies it holds are released
		m.proxy.pool.release(b.proxies.held)
		return nil, err
	}

	return &b, nil
}

// swap puts st and the stores b built from it in place of the ones of
// namespace ns. The setting goes last: the domain stage serves a new
// namespace only once all its stores are in.
func (m *Memory) swap(ns string, st *edgepb.Setting, b *stores) {
	m.route.Store(st.GetIngress().GetResource())
	m.cdnRules.Store(ns, st.GetDelivery())
	m.proxy.swap(ns, b.proxies)
	m.secRule.Swap(ns, b.secrules)
	m.scripts.Swap(ns, b.scripts)
	m.limiter.Store(ns, b.limiters)
	m.rulesets.Swap(ns, b.waf)
	m.swapCertificate(ns, b.cert)
	m.setting.Store(st)
}

// rejectLoad logs why the setting of namespace ns of resource id was not
// loaded: the namespace keeps the setting it runs, if any, else it is not
// served.
func (m *Memory) rejectLoad(id, ns string, err error) {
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
func secRules(s *edgepb.Setting) []*secrulepb.SecRule {
	rules := make([]*secrulepb.SecRule, 0, len(s.GetSecurity().GetSecrules()))
	for _, rule := range s.GetSecurity().GetSecrules() {
		rules = append(rules, rule.GetIngress())
	}

	return rules
}
