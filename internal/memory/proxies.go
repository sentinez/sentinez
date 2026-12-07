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

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/memory/upstream"
)

// ProxyMaker makes the reverse proxies of the upstreams: the
// szhttp.Server the edge serves on.
type ProxyMaker interface {
	AcceptReverse(target string,
		conf *tls.Config) (szhttp.ReverseProxy, error)
}

// proxies the reverse proxies of the namespaces, or their upstream
// addresses in passthrough mode.
type proxies struct {
	maker ProxyMaker
	rev   *upstream.ReverseProxy
	// pool the proxies of rev, closed once no namespace holds them
	pool *proxyPool
	// passthrough the upstream addresses of the namespaces in passthrough
	// mode
	passthrough *szsync.Map[string, []string]
}

// proxySet the proxies of the upstreams of a namespace, by server, or
// the upstream addresses of a namespace in passthrough mode.
type proxySet struct {
	proxies map[string]szhttp.ReverseProxy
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
	m.proxy.swap(s.GetIngress().GetResource().GetDomain(), set)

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

// build the proxies of the upstreams of res, by server, dialing with
// conf; the error joins the one of every upstream that fails.
func (p *proxies) build(res *edgepb.Resource,
	conf *tls.Config) (proxySet, error) {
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

		rproxy, err := p.newProxy(&set.held, target, conf)
		if err != nil {
			errs = append(errs, fmt.Errorf("reverse proxy: create: %w", err))
			continue
		}

		set.proxies[upstream.GetServer()] = rproxy
	}

	return set, errors.Join(errs...)
}

// newProxy the proxy to target, added to h. Without conf it is the one
// every namespace shares for that target, acquired from the pool, so its
// connections are pooled once and kept across loads; with conf it is the
// namespace's own.
func (p *proxies) newProxy(h *heldProxies, target string,
	conf *tls.Config) (szhttp.ReverseProxy, error) {
	if conf == nil {
		rproxy, err := p.pool.acquire(p.maker, target)
		if err != nil {
			return nil, err
		}

		h.shared = append(h.shared, target)

		return rproxy, nil
	}

	rproxy, err := p.maker.AcceptReverse(target, conf)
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
