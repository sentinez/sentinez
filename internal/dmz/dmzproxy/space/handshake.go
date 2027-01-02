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

package space

import (
	"crypto/tls"
	"net/netip"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network"
)

var _ network.PassthroughFunc = (*Registry)(nil).Passthrough

// Namespace of host, a domain the edge serves: the first label of its
// internal domain <namespace>.<SZ_EDGE_DOMAIN> when a resource holds it,
// else the namespace of the loaded setting whose custom domain it is.
func (r *Registry) Namespace(host string) (string, bool) {
	return r.hosts.Namespace(host)
}

// spaceOf the Space of the namespace of host and its name, false when the
// edge serves none.
func (r *Registry) spaceOf(host string) (string, *Space, bool) {
	ns, ok := r.Namespace(host)
	if !ok {
		return "", nil, false
	}

	s, ok := r.Space(ns)

	return ns, s, ok
}

// Terminates the namespace of the domain serverName, when the edge
// terminates its TLS: a namespace it has a setting of, not passed
// through. The handshake of any other name (unknown, none, passed
// through) is refused; the requests of the others take the namespace.
func (r *Registry) Terminates(serverName string) (string, bool) {
	ns, s, ok := r.spaceOf(serverName)
	if !ok || !s.Terminates() {
		return "", false
	}

	return ns, true
}

// Passthrough implements network.PassthroughFunc: the upstreams of the
// domain serverName, on port 443, when its TLS mode is passthrough. A
// domain without upstreams is not passed through: the edge refuses its
// handshake (Terminates).
func (r *Registry) Passthrough(serverName string) (network.Passthrough,
	bool) {
	_, s, ok := r.spaceOf(serverName)
	if !ok || len(s.Passthrough) == 0 {
		return network.Passthrough{}, false
	}

	return network.Passthrough{
		Addrs: s.Passthrough, Conns: s.Tenant.Conns(),
	}, true
}

// GetCertificate implements tls.Config.GetCertificate: the certificate the
// namespace of the server name serves for its custom domain. Any other name,
// the internal domains included, gets nil: the handshake falls back to
// tls.Config.Certificates, the one of the flags.
func (r *Registry) GetCertificate(hello *tls.ClientHelloInfo,
) (*tls.Certificate, error) {
	_, s, ok := r.spaceOf(hello.ServerName)
	if !ok || s.Resource().GetDomain() !=
		normalize.ResourceDomain(hello.ServerName) {
		return nil, nil
	}

	return s.Cert, nil
}

// Blocked reports whether namespace ns blocks the client at addr, the peer
// of a TLS handshake (Space.Blocked).
func (r *Registry) Blocked(ns string, addr netip.Addr) bool {
	s, ok := r.Space(ns)

	return ok && s.Blocked(addr, time.Now())
}

// BlocksClassical reports whether a secrule of namespace ns blocks the
// clients without a post-quantum key exchange, in the TLS handshake.
func (r *Registry) BlocksClassical(ns string) bool {
	s, ok := r.Space(ns)

	return ok && s.Classical
}

// UpstreamGuard the addresses the edge dials no upstream at, for the
// connections it passes through; the reverse proxies have it already.
func (r *Registry) UpstreamGuard() szhttp.UpstreamGuard {
	return r.builder.Upstream.Guard
}
