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

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/scripting"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/memory/secratelimits"
	"github.com/sentinez/sentinez/internal/memory/secrules"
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

// build the stores of st, the setting of namespace ns, storing nothing:
// the error joins the one of every store that fails.
func (m *MemStore) build(ns string, st *edgepb.Setting) (*stores, error) {
	var (
		b                            stores
		errProxy, errRule, errScript error
		errLimiter, errWAF, errCert  error
	)

	b.proxies, errProxy = m.buildProxies(m.server, st)
	b.secrules, errRule = secrules.Build(secRules(st))
	b.scripts, errScript = m.scripts.Build(ns, st.GetScripting().GetScripts())
	b.limiters, errLimiter = m.buildLimiters(st)
	b.waf, errWAF = buildRulesets(st)
	b.cert, errCert = m.buildCertificate(st)

	err := errors.Join(errProxy, errRule, errScript, errLimiter, errWAF,
		errCert)
	if err != nil {
		// not swapped in: the shared proxies it acquired are given back
		m.plainProxy.release(b.proxies.shared)
		return nil, err
	}

	return &b, nil
}

// swap puts st and the stores b built from it in place of the ones of
// namespace ns. The setting goes last: the domain stage serves a new
// namespace only once all its stores are in.
func (m *MemStore) swap(ns string, st *edgepb.Setting, b *stores) {
	m.route.Store(st.GetIngress().GetResource())
	m.cdnRules.Store(ns, st.GetDelivery())
	m.swapProxies(ns, b.proxies)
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
func (m *MemStore) rejectLoad(id, ns string, err error) {
	if _, errPrev := m.setting.Load(ns); errPrev == nil {
		szlog.Errorf("edge: setting of %s for %q rejected, the previous "+
			"one stays: %v", id, ns, err)

		return
	}

	szlog.Errorf("edge: setting of %s for %q rejected, %q is not served: "+
		"%v", id, ns, ns, err)
}
