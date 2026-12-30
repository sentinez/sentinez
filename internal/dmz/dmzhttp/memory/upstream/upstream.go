// Copyright 2025 Sentinéz Labs.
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

// Package upstream keeps the reverse proxies of the upstreams, by
// namespace: each namespace dials its upstreams with its own TLS settings
// (CAs and client certificate), so a proxy is never shared between two.
package upstream

import (
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

var _reverseProxyInst = &ReverseProxy{
	space: szsync.NewMap[string, map[Key]szhttp.ReverseProxy](),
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

// New returns the process-wide reverse proxy store.
func New() *ReverseProxy {
	return _reverseProxyInst
}

// ReverseProxy is a concurrent map of namespace to the proxies of its
// upstreams, by upstream Key. The map of a namespace is never changed
// once stored, only replaced.
type ReverseProxy struct {
	space *szsync.Map[string, map[Key]szhttp.ReverseProxy]
}

// Store sets the proxies of namespace ns, by upstream, in place of the
// previous ones.
func (rp *ReverseProxy) Store(ns string,
	proxies map[Key]szhttp.ReverseProxy) {
	rp.space.Store(ns, proxies)
}

// Load returns the proxy of namespace ns to its upstream target.
func (rp *ReverseProxy) Load(ns string, target Key,
) (szhttp.ReverseProxy, bool) {
	proxies, ok := rp.space.Load(ns)
	if !ok {
		return nil, false
	}

	proxy, ok := proxies[target]
	if !ok || proxy == nil {
		return nil, false
	}

	return proxy, true
}

// Delete drops the proxies of namespace ns.
func (rp *ReverseProxy) Delete(ns string) {
	rp.space.Delete(ns)
}
