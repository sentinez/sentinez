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
	"strconv"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
)

// _maxConnsLimit the highest bound on the connections to an upstream, as
// Upstream.max_conns validates it.
const _maxConnsLimit = 65535

// upstreamMaxConns the bound on the connections to an upstream of
// SZ_UPSTREAM_MAX_CONNS; unset: defaults.UpstreamMaxConns.
func upstreamMaxConns(conf *settingpb.Config) (int, error) {
	key := settingpb.Sz_SZ_UPSTREAM_MAX_CONNS

	value := conf.Get(key)
	if value == "" {
		return defaults.UpstreamMaxConns, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > _maxConnsLimit {
		return 0, fmt.Errorf("%s: %q: want 1 to %d", key, value,
			_maxConnsLimit)
	}

	return n, nil
}

// upstreamGuard the addresses SZ_UPSTREAM_DENY refuses for the upstreams,
// beside those no upstream has.
func upstreamGuard(conf *settingpb.Config) (szhttp.UpstreamGuard, error) {
	key := settingpb.Sz_SZ_UPSTREAM_DENY

	guard, err := szhttp.ParseUpstreamGuard(conf.Get(key))
	if err != nil {
		return guard, fmt.Errorf("%s: %w", key, err)
	}

	return guard, nil
}

// proxies the reverse proxies of the namespaces, or their upstream
// addresses in passthrough mode.
type proxies struct {
	// maker makes the reverse proxies of the upstreams: the AcceptReverse
	// of the engine the edge serves on
	maker szhttp.ReverseMaker
	rev   *upstream.ReverseProxy
	// pool the proxies of rev, closed once no namespace holds them
	pool *proxyPool
	// passthrough the upstream addresses of the namespaces in passthrough
	// mode
	passthrough *szsync.Map[string, []string]
	// maxConns bounds the connections to an upstream that sets no bound
	// of its own (SZ_UPSTREAM_MAX_CONNS)
	maxConns int
	// guard refuses the addresses an upstream may not resolve to
	// (SZ_UPSTREAM_DENY)
	guard szhttp.UpstreamGuard
}

// proxySet the proxies of the upstreams of a namespace, or the upstream
// addresses of a namespace in passthrough mode.
type proxySet struct {
	proxies map[upstream.Key]szhttp.ReverseProxy
	// held the proxies of the pool among proxies: proxies.swap hands
	// them to the namespace
	held        heldProxies
	passthrough []string
	// isPassthrough the listener forwards the connections of the
	// namespace, no request reaches its proxies
	isPassthrough bool
}

// loadReverseProxy builds the proxies of the upstreams of s, dialed with
// its upstream TLS settings, in place of the previous ones of its
// namespace. When those settings fail the namespace has no proxy: its
// upstreams are never dialed without the CAs or the client certificate it
// asks for. A namespace in passthrough mode has its upstream addresses
// instead, for the listener (see Passthrough).
func (m *Memory) loadReverseProxy(s *edgepb.Setting) error {
	set, err := m.buildProxies(s)
	m.proxy.swap(
		normalize.ResourceNamespace(s.GetIngress().GetResource()), set)

	return err
}

// buildProxies the proxySet of s, stored nowhere. When the upstream TLS
// settings of s, or one of its upstreams, fail the set is not served
// (see build).
func (m *Memory) buildProxies(s *edgepb.Setting) (proxySet, error) {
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

	return m.proxy.build(res, conf)
}

// swap replaces the proxies, or passthrough addresses, of ns with set; an
// empty set unloads ns. The proxies ns held are released once rev no
// longer serves them.
func (p *proxies) swap(ns string, set proxySet) {
	defer p.pool.swap(ns, set.held)

	if set.isPassthrough {
		p.rev.Delete(ns)
		p.passthrough.Store(ns, set.passthrough)

		return
	}

	p.passthrough.Delete(ns)
	if set.proxies == nil {
		p.rev.Delete(ns)
		return
	}

	p.rev.Store(ns, set.proxies)
}

// build the proxies of the upstreams of res, dialing with conf; the
// upstreams of one target, as when the TLS mode gives them all the same
// protocol, share one. The error joins the one of every upstream that
// fails.
func (p *proxies) build(res *edgepb.Resource,
	conf *tls.Config) (proxySet, error) {
	upstreams := upstreamsOf(res)
	set := proxySet{proxies: make(map[upstream.Key]szhttp.ReverseProxy,
		len(upstreams))}
	byTarget := make(map[string]szhttp.ReverseProxy, len(upstreams))

	var errs []error
	for _, u := range upstreams {
		target, err := targetOf(res.GetTlsMode(), u)
		if err != nil {
			errs = append(errs, fmt.Errorf("reverse proxy: target: %w", err))
			continue
		}

		rproxy, ok := byTarget[target]
		if !ok {
			rproxy, err = p.newProxy(&set.held, target, szhttp.ReverseOptions{
				TLS: conf, MaxConns: p.maxConnsOf(u),
			})
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("reverse proxy: create: %w", err))
			continue
		}

		byTarget[target] = rproxy
		set.proxies[upstream.KeyOf(u)] = rproxy
	}

	return set, errors.Join(errs...)
}

// maxConnsOf the bound on the connections to upstream: its own, else the
// edge-wide one.
func (p *proxies) maxConnsOf(upstream *edgepb.Upstream) int {
	if n := upstream.GetMaxConns(); n > 0 {
		return int(n)
	}

	return p.maxConns
}

// newProxy the proxy to target, added to h. Without opts.TLS it is the
// one every namespace shares for that target and bound, acquired from the
// pool, so its connections are pooled (and bounded) once and kept across
// loads; with opts.TLS it is the namespace's own.
func (p *proxies) newProxy(h *heldProxies, target string,
	opts szhttp.ReverseOptions) (szhttp.ReverseProxy, error) {
	opts.Guard = p.guard
	if opts.TLS == nil {
		key := sharedKey{target: target, maxConns: opts.MaxConns}

		rproxy, err := p.pool.acquire(p.maker, key, p.guard)
		if err != nil {
			return nil, err
		}

		h.shared = append(h.shared, key)

		return rproxy, nil
	}

	rproxy, err := p.maker(target, opts)
	if err != nil {
		return nil, err
	}

	h.own = append(h.own, rproxy)

	return rproxy, nil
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
	protocol, ok := _modeProtocol[mode]
	if !ok {
		protocol = upstream.GetProtocol()
	}

	switch protocol {
	case _protocolHTTP:
		return "http://" + upstream.GetServer(), nil
	case _protocolHTTPS:
		return "https://" + upstream.GetServer(), nil
	default:
		return "", fmt.Errorf("unsupported protocol: %v", protocol)
	}
}

// upstreamsOf the upstreams of res with a server, each server once per
// protocol, in the order of its locations: the first one gives the bound.
func upstreamsOf(res *edgepb.Resource) []*edgepb.Upstream {
	var (
		upstreams []*edgepb.Upstream
		seen      = make(map[upstream.Key]struct{})
	)

	for _, loc := range res.GetLocations() {
		for _, u := range loc.GetProxyPass() {
			key := upstream.KeyOf(u)
			if _, ok := seen[key]; ok || key.Server == "" {
				continue
			}

			seen[key] = struct{}{}
			upstreams = append(upstreams, u)
		}
	}

	return upstreams
}
