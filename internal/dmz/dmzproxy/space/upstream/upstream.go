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

// Package upstream keeps the reverse proxies of the upstreams of a
// namespace: its own, so that no other one uses up its connections.
package upstream

import (
	"crypto/tls"
	"errors"
	"fmt"
	"slices"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

const (
	_protocolHTTP  = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP
	_protocolHTTPS = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS
)

// _modeProtocol the protocol a TLS mode dials every upstream with; a mode
// left out follows the protocol of each upstream.
var _modeProtocol = map[edgepb.TlsMode]edgepb.ProxyProtocol{
	edgepb.TlsMode_TLS_MODE_TERMINATE: _protocolHTTP,
	edgepb.TlsMode_TLS_MODE_REENCRYPT: _protocolHTTPS,
}

// Key an upstream of a namespace: a server is dialed with the protocol of
// each location, so one used over HTTP and HTTPS has a proxy for each.
type Key struct {
	Server   string
	Protocol edgepb.ProxyProtocol
}

// KeyOf the key of u.
func KeyOf(u *edgepb.Upstream) Key {
	return Key{Server: u.GetServer(), Protocol: u.GetProtocol()}
}

// Set the reverse proxies of the upstreams of a namespace, never changed
// once built. A nil Set has none.
type Set struct {
	byKey map[Key]szhttp.ReverseProxy
	// proxies the ones of byKey, each once: the upstreams of one target
	// share one
	proxies []*proxy
}

// proxy a reverse proxy and what it dials.
type proxy struct {
	szhttp.ReverseProxy

	target   string
	maxConns int
	// ownTLS dials with the TLS settings of its Set: no other one takes it
	// over
	ownTLS bool
}

// Maker makes the proxies of the sets.
type Maker struct {
	// Reverse makes a reverse proxy: the AcceptReverse of the engine the
	// edge serves on
	Reverse szhttp.ReverseMaker
	// MaxConns bounds the connections to an upstream that sets no bound
	// of its own (SZ_UPSTREAM_MAX_CONNS)
	MaxConns int
	// Guard refuses the addresses an upstream may not resolve to
	// (SZ_UPSTREAM_DENY)
	Guard szhttp.UpstreamGuard
}

// Dial how the proxies of a set dial their upstreams.
type Dial struct {
	// TLS settings of the set, nil for the defaults of the transport
	TLS *tls.Config
	// Conns bounds the connections of the proxies together, with those of
	// every set it is given to; nil: unbounded
	Conns szhttp.ConnQuota
}

// Build the proxies of the upstreams of res, dialing as how says. A proxy of
// prev, the set the namespace runs under the same how.Conns, to the same
// target under the same bound is kept, with its connections, unless it has
// TLS settings of its own. The error joins the one of every upstream that
// fails; the proxies made are then closed.
func (m Maker) Build(prev *Set, res *edgepb.Resource, how Dial,
) (*Set, error) {
	upstreams := Of(res)
	s := &Set{byKey: make(map[Key]szhttp.ReverseProxy, len(upstreams))}

	var errs []error
	for _, u := range upstreams {
		p, err := m.proxy(s, prev, res.GetTlsMode(), u, how)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		s.byKey[KeyOf(u)] = p.ReverseProxy
	}

	if err := errors.Join(errs...); err != nil {
		s.Release(prev)
		return nil, err
	}

	return s, nil
}

// proxy the one to u in mode: the one s has for its target, else the one of
// prev, else a new one, added to s.
func (m Maker) proxy(s, prev *Set, mode edgepb.TlsMode, u *edgepb.Upstream,
	how Dial) (*proxy, error) {
	target, err := targetOf(mode, u)
	if err != nil {
		return nil, fmt.Errorf("reverse proxy: target: %w", err)
	}

	dials := func(p *proxy) bool { return p.target == target }
	if p := s.find(dials); p != nil {
		return p, nil
	}

	opts := szhttp.ReverseOptions{
		TLS: how.TLS, MaxConns: m.maxConnsOf(u),
		UpstreamDial: szhttp.UpstreamDial{
			Guard: m.Guard, Conns: how.Conns,
		},
	}

	p := prev.find(func(p *proxy) bool {
		return how.TLS == nil && !p.ownTLS && dials(p) &&
			p.maxConns == opts.MaxConns
	})
	if p == nil {
		rev, err := m.Reverse(target, opts)
		if err != nil {
			return nil, fmt.Errorf("reverse proxy: create: %w", err)
		}

		p = &proxy{ReverseProxy: rev, target: target,
			maxConns: opts.MaxConns, ownTLS: how.TLS != nil}
	}

	s.proxies = append(s.proxies, p)

	return p, nil
}

// maxConnsOf the bound on the connections to u: its own, else the edge-wide
// one.
func (m Maker) maxConnsOf(u *edgepb.Upstream) int {
	if n := u.GetMaxConns(); n > 0 {
		return int(n)
	}

	return m.MaxConns
}

// Load returns the proxy to the upstream key.
func (s *Set) Load(key Key) (szhttp.ReverseProxy, bool) {
	if s == nil {
		return nil, false
	}

	p, ok := s.byKey[key]

	return p, ok
}

// Release closes the idle connections of the proxies of s that kept has not,
// rather than leave them to their idle timeout. A request in flight on one is
// not cut.
func (s *Set) Release(kept *Set) {
	if s == nil {
		return
	}

	for _, p := range s.proxies {
		if kept == nil || !slices.Contains(kept.proxies, p) {
			p.CloseIdleConnections()
		}
	}
}

// Reclaim closes the idle connections of the proxies of s, one proxy after
// another until enough reports that no more are needed, and returns whether
// it did.
func (s *Set) Reclaim(enough func() bool) bool {
	if s == nil {
		return false
	}

	return slices.ContainsFunc(s.proxies, func(p *proxy) bool {
		p.CloseIdleConnections()

		return enough()
	})
}

// find the first proxy of s is reports, nil for none.
func (s *Set) find(is func(*proxy) bool) *proxy {
	if s == nil {
		return nil
	}

	if i := slices.IndexFunc(s.proxies, is); i >= 0 {
		return s.proxies[i]
	}

	return nil
}

// targetOf the target of the proxy to u, of the protocol mode asks for.
func targetOf(mode edgepb.TlsMode, u *edgepb.Upstream) (string, error) {
	protocol, ok := _modeProtocol[mode]
	if !ok {
		protocol = u.GetProtocol()
	}

	switch protocol {
	case _protocolHTTP:
		return "http://" + u.GetServer(), nil
	case _protocolHTTPS:
		return "https://" + u.GetServer(), nil
	default:
		return "", fmt.Errorf("unsupported protocol: %v", protocol)
	}
}

// Of the upstreams of res with a server, each server once per protocol, in
// the order of its locations: the first one gives the bound.
func Of(res *edgepb.Resource) []*edgepb.Upstream {
	var (
		upstreams []*edgepb.Upstream
		seen      = make(map[Key]struct{})
	)

	for _, loc := range res.GetLocations() {
		for _, u := range loc.GetProxyPass() {
			key := KeyOf(u)
			if _, ok := seen[key]; ok || key.Server == "" {
				continue
			}

			seen[key] = struct{}{}
			upstreams = append(upstreams, u)
		}
	}

	return upstreams
}
