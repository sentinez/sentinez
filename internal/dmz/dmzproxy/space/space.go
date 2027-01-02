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

// Package space keeps what the edge runs. A Space, built from the setting of a
// namespace, owns all the edge runs for it: two namespaces share nothing but
// the edge itself, so none reads, uses up or unloads what another one holds.
// The Registry has the Space of each namespace the edge serves, and keeps them
// equal to the settings of its sources.
//
// The parts are packages of their own: the sources of the settings (sources,
// central), who holds the namespaces and the domains (directory), what a
// tenant may take (tenant), and one package per part of a Space.
package space

import (
	"crypto/tls"
	"encoding/binary"
	"net/netip"
	"time"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/szscript"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/blocklist"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/rooms"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/routes"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secratelimits"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/trafficrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/upstream"
)

const _passthrough = edgepb.TlsMode_TLS_MODE_PASSTHROUGH

// _empty the Space of a request no stage resolved yet.
var _empty = &Space{}

// Space what the edge runs for a namespace, all of it built from one
// setting. It is never changed once built: a reload puts another one in its
// place, so a request runs on one setting from its first stage to its last.
// What lasts longer than a setting, as the counters of the limiters, is taken
// over by the next Space (Builder.Build).
type Space struct {
	// Setting the one the Space is built from, normalized
	Setting *edgepb.Setting
	// Tenant who the edge counts what the Space uses on: the spaces of a
	// tenant share one
	Tenant *tenant.Tenant
	// CacheScope starts the keys of the responses the Space caches: none
	// is served to another tenant, resource or namespace
	CacheScope []byte

	Routes routes.Table
	// Upstreams the reverse proxies of Routes; none in passthrough mode
	Upstreams *upstream.Set
	// Passthrough the upstream addresses in passthrough mode: the listener
	// forwards the connections, no request reaches the Space
	Passthrough []string
	// Cert the certificate of the custom domain, nil without one
	Cert *tls.Certificate

	Scripts      []*szscript.Program
	SecRules     []secrules.Entry
	Limiters     []secratelimits.Entry
	WAF          coraza.WAF
	CDNRules     []cdnrules.Entry
	TrafficRules []trafficrules.Entry
	Rooms        rooms.Rooms

	// Clients the clients Limiters block in the TLS handshake, nil when
	// none of them does
	Clients *blocklist.Clients
	// Ranges the IP ranges SecRules block in the TLS handshake
	Ranges *blocklist.Ranges
	// Classical whether SecRules block the clients without a post-quantum
	// key exchange in the TLS handshake
	Classical bool
}

// Of the Space the domain stage resolved the request ctx to, until the
// request ends; an empty one before that stage.
func Of(ctx szhttp.Context) *Space {
	if ctx == nil {
		return _empty
	}

	if s, ok := ctx.Scope().(*Space); ok && s != nil {
		return s
	}

	return _empty
}

// setting of s, nil for a nil Space.
func (s *Space) setting() *edgepb.Setting {
	if s == nil {
		return nil
	}

	return s.Setting
}

// Resource the resource of the setting of s; nil for a nil Space.
func (s *Space) Resource() *edgepb.Resource {
	return s.setting().GetIngress().GetResource()
}

// Terminates reports whether the edge terminates the TLS of the namespace:
// it does not in passthrough mode.
func (s *Space) Terminates() bool {
	return s.Resource().GetTlsMode() != _passthrough
}

// Blocked reports whether the client at addr, the peer of a TLS handshake,
// is blocked at now: by a limiter or by an IP range. It takes no lock.
func (s *Space) Blocked(addr netip.Addr, now time.Time) bool {
	return s.Clients.Blocked(addr, now) || s.Ranges.Contains(addr)
}

// Start makes s, just built, the one its namespace runs next: what it took
// over from the previous one follows its setting from now on. Its tenant may
// reclaim its idle connections until it is released.
func (s *Space) Start() {
	s.Rooms.Apply()
	s.Tenant.Run(s.Upstreams)
}

// Release ends s, which its namespace runs no more, or never did: it closes
// its idle connections to its upstreams, but for what kept, the Space in its
// place, took over; nil for none.
func (s *Space) Release(kept *Space) {
	if s == nil {
		return
	}

	var upstreams *upstream.Set
	if kept != nil {
		upstreams = kept.Upstreams
	}

	s.Upstreams.Release(upstreams)
	s.Tenant.Stop(s.Upstreams)
}

func tenantOf(st *edgepb.Setting) string {
	return st.GetMetadata().GetTenantId()
}

// cacheScope the tenant, the resource and the namespace of st, each after
// its length: no two scopes are the same, nor the start of another. The
// tenant and the resource tell apart two owners of a namespace, one after the
// other.
func cacheScope(st *edgepb.Setting) []byte {
	res := st.GetIngress().GetResource()

	var scope []byte
	for _, part := range []string{
		tenantOf(st), res.GetId(), res.GetNamespace(),
	} {
		scope = binary.AppendUvarint(scope, uint64(len(part)))
		scope = append(scope, part...)
	}

	return scope
}
