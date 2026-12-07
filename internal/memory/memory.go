// Copyright 2025 Duc-Hung Ho.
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

// Package memory ...
package memory

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szlimiter"
	"github.com/sentinez/core/szrule"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szseal"
	"github.com/sentinez/pkg/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/memory/cdnrules"
	"github.com/sentinez/sentinez/internal/memory/certificates"
	"github.com/sentinez/sentinez/internal/memory/routes"
	"github.com/sentinez/sentinez/internal/memory/scripts"
	"github.com/sentinez/sentinez/internal/memory/secratelimits"
	"github.com/sentinez/sentinez/internal/memory/secrules"
	"github.com/sentinez/sentinez/internal/memory/secrulesets"
	"github.com/sentinez/sentinez/internal/memory/settings"
	"github.com/sentinez/sentinez/internal/memory/upstream"
	"github.com/sentinez/sentinez/pkg/cluster"
)

var (
	_store  *MemStore
	_lock   sync.Mutex
	_shared *cluster.Cluster

	errLimiterNoExpr = errors.New("missing ingress expr or script")
)

func NewMemStore(conf *settingpb.Config) (*MemStore, error) {
	_lock.Lock()
	defer _lock.Unlock()

	if _store != nil {
		return _store, nil
	}

	sealer, err := newSealer(conf)
	if err != nil {
		return nil, err
	}

	shared, err := cluster.NewCluster(conf)
	if err != nil {
		return nil, err
	}

	// assigned, not declared: Shutdown stops the global cluster
	_shared = shared

	_shared.Start()

	_store = newMemStore(shared, sealer)

	return _store, nil
}

func newMemStore(shared *cluster.Cluster, sealer *szseal.Sealer,
) *MemStore {
	return &MemStore{
		synced:       newSettingSync(shared, _settingsMap),
		central:      newSettingSync(shared, _centralMap),
		owners:       make(map[string]string),
		locals:       szsync.NewMap[string, *edgepb.Setting](),
		setting:      settings.New(),
		limiter:      secratelimits.New(),
		revProxy:     upstream.New(),
		plainProxy:   newSharedProxies(),
		ownProxy:     newOwnProxies(),
		passthrough:  szsync.NewMap[string, []string](),
		route:        routes.New(),
		secRule:      secrules.New(),
		scripts:      scripts.New(),
		rulesets:     secrulesets.New(),
		cdnRules:     cdnrules.New(),
		certificates: certificates.New(),
		sealer:       sealer,
	}
}

type MemStore struct {
	// synced holds the settings of every edge of the cluster, by
	// resource id; each change rebuilds the stores below (sync.go)
	synced *settingSync
	// central holds the settings built from centraldata, by resource id;
	// the leader writes it through CentralSink (central.go)
	central *settingSync
	server  szhttp.Server
	// owners maps a namespace to the resource id that holds it
	ownersMu sync.Mutex
	owners   map[string]string
	// locals the settings of this edge's file that are not synced, by
	// namespace: loaded back when centraldata releases the namespace
	locals *szsync.Map[string, *edgepb.Setting]

	setting  *settings.Setting
	limiter  *secratelimits.Limiter
	revProxy *upstream.ReverseProxy
	// plainProxy the proxies without upstream TLS settings, by target:
	// shared by every namespace dialing that target, closed once none
	// does
	plainProxy *sharedProxies
	// ownProxy the proxies with upstream TLS settings, by namespace:
	// closed once a swap or an unload replaces them
	ownProxy *ownProxies
	// passthrough the upstream addresses of the namespaces in passthrough
	// mode
	passthrough  *szsync.Map[string, []string]
	route        *routes.Router
	secRule      *secrules.SecRule
	scripts      *scripts.Scripts
	rulesets     *secrulesets.Rulesets
	cdnRules     *cdnrules.Rule
	certificates *certificates.Certificates
	// sealer opens the certificates of the settings; nil without
	// SZ_DATA_KEY
	sealer *szseal.Sealer
}

func (m *MemStore) Shutdown(ctx context.Context) error {
	if _shared == nil {
		return nil
	}

	if err := m.synced.Close(); err != nil {
		szlog.Warnf("edge: close settings sync: %v", err)
	}

	if err := m.central.Close(); err != nil {
		szlog.Warnf("edge: close centraldata sync: %v", err)
	}

	return _shared.Shutdown(ctx)
}

func (m *MemStore) Rulesets() *secrulesets.Rulesets {
	if m == nil {
		return nil
	}

	return m.rulesets
}

func (m *MemStore) SecRule() *secrules.SecRule {
	if m == nil {
		return nil
	}

	return m.secRule
}

func (m *MemStore) Scripts() *scripts.Scripts {
	if m == nil {
		return nil
	}

	return m.scripts
}

func (m *MemStore) Route() *routes.Router {
	if m == nil {
		return nil
	}

	return m.route
}

func (m *MemStore) ReverseProxy() *upstream.ReverseProxy {
	if m == nil {
		return nil
	}

	return m.revProxy
}

// Cluster the Olric cluster this edge belongs to.
func (m *MemStore) Cluster() *cluster.Cluster {
	if m == nil {
		return nil
	}

	return _shared
}

func (m *MemStore) Limiter() *secratelimits.Limiter {
	if m == nil {
		return nil
	}

	return m.limiter
}

func (m *MemStore) Setting() *settings.Setting {
	if m == nil {
		return nil
	}

	return m.setting
}

// Certificates the certificates the edge serves, by domain.
func (m *MemStore) Certificates() *certificates.Certificates {
	if m == nil {
		return nil
	}

	return m.certificates
}

func (m *MemStore) CDNRules() *cdnrules.Rule {
	if m == nil {
		return nil
	}

	return m.cdnRules
}

func (m *MemStore) LoadCDNRule(st ...*edgepb.Setting) error {
	for _, s := range st {
		ns := s.GetIngress().GetResource().GetDomain()
		m.cdnRules.Store(ns, s.GetDelivery())
	}

	return nil
}

func (m *MemStore) LoadRouter(s *edgepb.Setting) error {
	m.route.Store(s.GetIngress().GetResource())
	return nil
}

// LoadReverseProxy builds the proxies of the upstreams of s, dialed with
// its upstream TLS settings, in place of the previous ones of its
// namespace. When those settings fail the namespace has no proxy: its
// upstreams are never dialed without the CAs or the client certificate it
// asks for. A namespace in passthrough mode has its upstream addresses
// instead, for the listener (see Passthrough).
func (m *MemStore) LoadReverseProxy(
	server szhttp.Server, s *edgepb.Setting) error {

	set, err := m.buildProxies(server, s)
	m.swapProxies(s.GetIngress().GetResource().GetDomain(), set)

	return err
}

// proxySet the proxies of the upstreams of a namespace, by server, or
// the upstream addresses of a namespace in passthrough mode.
type proxySet struct {
	proxies map[string]szhttp.ReverseProxy
	// shared the targets of the proxies of plainProxy among proxies,
	// each acquired: swapProxies hands them to the namespace
	shared []string
	// own the proxies among proxies that are the namespace's own, with
	// its upstream TLS settings
	own         []szhttp.ReverseProxy
	passthrough []string
	// isPassthrough the listener forwards the connections of the
	// namespace, no request reaches its proxies
	isPassthrough bool
}

// buildProxies the proxySet of s, stored nowhere. When the upstream TLS
// settings of s fail it has no proxy; an upstream that fails is left out.
func (m *MemStore) buildProxies(server szhttp.Server, s *edgepb.Setting,
) (proxySet, error) {
	res := s.GetIngress().GetResource()
	if res.GetTlsMode() == _passthrough {
		return proxySet{
			passthrough: passthroughAddrs(res), isPassthrough: true,
		}, nil
	}

	conf, err := m.upstreamTLS(s)
	if err != nil {
		return proxySet{}, fmt.Errorf("reverse proxy: upstream tls: %w", err)
	}

	return m.newReverseProxies(server, res, conf)
}

// swapProxies replaces the proxies, or passthrough addresses, of ns with
// set: the shared proxies ns no longer uses are released, its own
// previous ones closed.
func (m *MemStore) swapProxies(ns string, set proxySet) {
	m.plainProxy.use(ns, set.shared)
	// once revProxy no longer serves them
	defer m.ownProxy.swap(ns, set.own)

	if set.isPassthrough {
		m.revProxy.Delete(ns)
		m.passthrough.Store(ns, set.passthrough)

		return
	}

	m.passthrough.Delete(ns)
	if set.proxies == nil {
		m.revProxy.Delete(ns)
		return
	}

	m.revProxy.Store(ns, set.proxies)
}

// newReverseProxies the proxies of the upstreams of res, by server,
// dialing with conf; an upstream that fails is left out.
func (m *MemStore) newReverseProxies(server szhttp.Server,
	res *edgepb.Resource, conf *tls.Config,
) (proxySet, error) {

	servers := upstreamServers(res)
	set := proxySet{
		proxies: make(map[string]szhttp.ReverseProxy, len(servers)),
	}

	var errs []error
	for _, upstream := range servers {
		target, err := targetOf(res.GetTlsMode(), upstream)
		if err != nil {
			errs = append(errs, fmt.Errorf("reverse proxy: target: %w", err))
			continue
		}

		rproxy, err := m.newReverseProxy(server, target, conf)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		if conf == nil {
			set.shared = append(set.shared, target)
		} else {
			set.own = append(set.own, rproxy)
		}

		set.proxies[upstream.GetServer()] = rproxy
	}

	return set, errors.Join(errs...)
}

// newReverseProxy the proxy to target. Without conf it is the one every
// namespace shares for that target, acquired from plainProxy, so its
// connections are pooled once and kept across loads; with conf it is the
// namespace's own.
func (m *MemStore) newReverseProxy(server szhttp.Server, target string,
	conf *tls.Config,
) (szhttp.ReverseProxy, error) {
	accept := func() (szhttp.ReverseProxy, error) {
		rproxy, err := server.AcceptReverse(target, conf)
		if err != nil {
			return nil, fmt.Errorf("reverse proxy: create: %w", err)
		}

		return rproxy, nil
	}

	if conf != nil {
		return accept()
	}

	return m.plainProxy.acquire(target, accept)
}

// _modeProtocol the protocol a TLS mode dials every upstream with; a mode
// left out follows the protocol of each upstream.
var _modeProtocol = map[edgepb.TlsMode]edgepb.ProxyProtocol{
	edgepb.TlsMode_TLS_MODE_TERMINATE: _protocolHTTP,
	edgepb.TlsMode_TLS_MODE_REENCRYPT: _protocolHTTPS,
}

const (
	_protocolHTTP  = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP
	_protocolHTTPS = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS
)

// targetOf the target of the proxy to upstream, of the protocol mode asks
// for.
func targetOf(mode edgepb.TlsMode, upstream *edgepb.Upstream,
) (string, error) {
	if protocol, ok := _modeProtocol[mode]; ok {
		upstream = &edgepb.Upstream{
			Server: upstream.GetServer(), Protocol: protocol,
		}
	}

	return szhttp.Upstream2Target(upstream)
}

// upstreamServers the upstreams of res with a server, each server once, in
// the order of its locations.
func upstreamServers(res *edgepb.Resource) []*edgepb.Upstream {
	var (
		upstreams []*edgepb.Upstream
		seen      = make(map[string]struct{})
	)

	for _, loc := range res.GetLocations() {
		for _, upstream := range loc.GetProxyPass() {
			server := upstream.GetServer()
			if _, ok := seen[server]; ok || server == "" {
				continue
			}

			seen[server] = struct{}{}
			upstreams = append(upstreams, upstream)
		}
	}

	return upstreams
}

// LoadRateLimiter replaces the limiters of the namespace of s; a limiter
// that fails leaves the previous ones in place.
func (m *MemStore) LoadRateLimiter(s *edgepb.Setting) error {
	entries, err := m.buildLimiters(s)
	if err != nil {
		return err
	}

	m.limiter.Store(s.GetIngress().GetResource().GetDomain(), entries)

	return nil
}

// buildLimiters the active limiters of s, stored nowhere; a limiter the
// namespace runs with the same settings is kept, with its counters.
func (m *MemStore) buildLimiters(s *edgepb.Setting,
) ([]secratelimits.Entry, error) {
	ns := s.GetIngress().GetResource().GetDomain()
	limiters := s.GetSecurity().GetLimiters()
	entries := make([]secratelimits.Entry, 0, len(limiters))
	prev := m.limiter.Load(ns)

	for i, l := range limiters {
		if err := checkLimiter(l); err != nil {
			return nil, fmt.Errorf("rate limiter %d: %w", i, err)
		}

		if l.GetIngress().GetStatus() != typepb.Status_STATUS_ACTIVE {
			szlog.Infof("edge:limiter: ignore '%s'", ns)
			continue
		}

		entry, err := newLimiterEntry(l, prev)
		if err != nil {
			return nil, fmt.Errorf("rate limiter: parse: %w", err)
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// checkLimiter a limiter must say what it counts: an expr, a nil one would
// match every request, or a script (scripts.KeyRule rejects both).
func checkLimiter(l *edgepb.RateLimit) error {
	rule := l.GetIngress()
	if len(rule.GetExpr().GetOrCondition()) == 0 && rule.GetScript() == "" {
		return errLimiterNoExpr
	}

	return nil
}

func (m *MemStore) LoadRulesets(s *edgepb.Setting) error {
	waf, err := buildRulesets(s)
	if err != nil {
		return err
	}

	m.rulesets.Swap(s.GetIngress().GetResource().GetDomain(), waf)

	return nil
}

// buildRulesets the WAF of s, stored nowhere; nil when it runs no CRS.
func buildRulesets(s *edgepb.Setting) (coraza.WAF, error) {
	waf, err := secrulesets.Build(s.GetSecurity().GetRuleset())
	if err != nil {
		return nil, fmt.Errorf("rulesets: init coraza waf: %w", err)
	}

	return waf, nil
}

func (m *MemStore) LoadSecRule(s *edgepb.Setting) error {
	return m.secRule.Store(s.GetIngress().GetResource().GetDomain(),
		secRules(s))
}

// secRules the rules of the secrules of s.
func secRules(s *edgepb.Setting) []*secrulepb.SecRule {
	rules := make([]*secrulepb.SecRule, 0, len(s.GetSecurity().GetSecrules()))
	for _, rule := range s.GetSecurity().GetSecrules() {
		rules = append(rules, rule.GetIngress())
	}

	return rules
}

// LoadScripts compiles the Lua scripts of s.
func (m *MemStore) LoadScripts(s *edgepb.Setting) error {
	return m.scripts.Store(
		s.GetIngress().GetResource().GetDomain(),
		s.GetScripting().GetScripts(),
	)
}

// newLimiterEntry builds the entry of l, keeping the counters of its
// limiter in prev, the entries loaded before, when its settings are the
// same: a reload of the namespace does not unblock the limited clients.
func newLimiterEntry(l *edgepb.RateLimit,
	prev []secratelimits.Entry) (secratelimits.Entry, error) {
	size, err := time.ParseDuration(l.GetTimeWindow())
	if err != nil {
		return secratelimits.Entry{}, fmt.Errorf("time window: %w", err)
	}

	timeout, err := time.ParseDuration(l.GetTimeout())
	if err != nil {
		return secratelimits.Entry{}, fmt.Errorf("timeout: %w", err)
	}

	rule, err := scripts.KeyRule(l.GetIngress())
	if err != nil {
		return secratelimits.Entry{}, err
	}

	return secratelimits.Entry{
		Eval: szrule.NewEval(rule.GetId(), rule.GetExpr()),
		Rule: rule,
		Limiter: reuseLimiter(prev, rule.GetId(), timeout, size,
			l.GetMaxRequests()),
	}, nil
}

// reuseLimiter returns the limiter of the rule id in prev if it has the
// same settings, otherwise a new one.
func reuseLimiter(prev []secratelimits.Entry, id string,
	timeout, size time.Duration, limit int64) *szlimiter.RateLimiter {
	for _, e := range prev {
		lim := e.Limiter
		if id != "" && e.Rule.GetId() == id && lim.Timeout() == timeout &&
			lim.Size() == size && lim.Limit() == limit {
			return lim
		}
	}

	return szlimiter.NewRateLimiter(timeout, size, limit)
}
