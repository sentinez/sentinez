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

package dmzproxy

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/network"
)

// tlsOptions the TLS of the edge: the certificate of the flags, else the
// ones of the domains. The config is also the one QUIC listens with. The
// clients a namespace blocks (Space.Blocked: its limiters, the IP ranges of
// its secrules) are refused and counted, unless their peer is one of
// proxies. So are the clients without a post-quantum key exchange, where
// a secrule blocks them (Space.Classical), the proxies included.
func (p *Proxy) tlsOptions(proxies szhttp.TrustedProxies) (
	[]szhttp.ServerOption, *tls.Config, error) {
	certFile := p.conf.GetFlag().GetCertFile()
	keyFile := p.conf.GetFlag().GetCertKeyFile()

	conf, err := newTLSConfig(certFile, keyFile, tlsDomains{
		getCert:    p.spaces.GetCertificate,
		terminates: p.spaces.Terminates,
		blocked:    blockedPeer(proxies, p.refused.add),
		classical:  classicalPeer(p.classical.add),
		accepted:   p.onConn,
	})
	if err != nil {
		return nil, nil, err
	}

	return []szhttp.ServerOption{
		szhttp.WithCertificate(certFile, keyFile),
		szhttp.WithTLSConfig(conf),
	}, conf, nil
}

// tlsDomains the domains the edge terminates the TLS of.
type tlsDomains struct {
	// getCert the certificate of a domain, nil when it has none
	getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	// terminates Registry.Terminates
	terminates func(serverName string) (*space.Space, bool)
	// blocked whether s blocks the client at remote; nil blocks none
	blocked func(s *space.Space, remote net.Addr) bool
	// classical whether s refuses a client supporting groups, for want of
	// a post-quantum one; nil refuses none
	classical func(s *space.Space, groups []tls.CurveID) bool
	// accepted is told each connection terminated, of namespace ns; nil
	// for none
	accepted func(ns string, conn network.ClientConn)
}

// errBlocked the handshake of a client a limiter of the namespace blocks.
var errBlocked = errors.New("client blocked")

// blockedPeer reports whether a Space blocks the peer of a connection,
// unless the peer is one of proxies: its address is not the one of the
// client then. The namespace of each peer it blocks is told to refused.
func blockedPeer(proxies szhttp.TrustedProxies, refused func(ns string),
) func(*space.Space, net.Addr) bool {
	return func(s *space.Space, remote net.Addr) bool {
		peer, ok := network.PeerAddr(remote)
		addr := peer.Addr()
		// blocked first: nearly always false, it spares the proxies scan
		if !ok || !s.Blocked(addr, time.Now()) ||
			proxies.TrustsAddr(addr) {
			return false
		}

		refused(s.Resource().GetNamespace())

		return true
	}
}

// classicalPeer reports whether a Space refuses a client supporting groups,
// as it has no hybrid and the Space blocks such clients. The namespace of
// each one refused is told to refused. The address of the client does not
// matter, not even a trusted proxy: the rule is on the connection, whoever
// makes it.
func classicalPeer(refused func(ns string),
) func(*space.Space, []tls.CurveID) bool {
	supported := szhttp.TLSHybrids()

	return func(s *space.Space, groups []tls.CurveID) bool {
		if !s.Classical || slices.ContainsFunc(groups,
			func(g tls.CurveID) bool {
				return slices.Contains(supported, g)
			}) {
			return false
		}

		refused(s.Resource().GetNamespace())

		return true
	}
}

// newTLSConfig serves the certificate getCert gives for the domain the
// client names, else the one of the files. The files are loaded up front:
// the QUIC listener clones the config when it is created, so only getCert,
// called on each handshake, can serve certificates added later.
func newTLSConfig(certFile, keyFile string, d tlsDomains,
) (*tls.Config, error) {
	conf := &tls.Config{
		GetCertificate: d.getCert,
		MinVersion:     tls.VersionTLS13,
	}

	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load certificate: %w", err)
		}

		// every domain has a certificate then, the one of the files
		conf.Certificates = []tls.Certificate{cert}
	}

	conf.GetConfigForClient = configForClient(conf, d)

	return conf, nil
}

// configForClient fails the handshake of a name the edge does not
// terminate with unrecognized_name, the one of a client the namespace
// blocks (errBlocked), and the one of a client it refuses for want of a
// post-quantum key exchange with handshake_failure. It remembers the
// fingerprint and the namespace of the others for their requests
// (RememberHello), and resumes no session of a domain getCert has
// no certificate for: a resumed handshake picks no certificate.
func configForClient(conf *tls.Config, d tlsDomains,
) func(*tls.ClientHelloInfo) (*tls.Config, error) {
	noResume := conf.Clone()
	noResume.SessionTicketsDisabled = true
	unserved, hybridOnly := refusingConfigs()
	// read now: the engine sets the certificates of conf again as it starts,
	// when the QUIC listener already takes handshakes
	anyDomain := len(conf.Certificates) != 0

	return func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
		s, ok := d.terminates(chi.ServerName)
		if !ok {
			return unserved, nil
		}

		if d.isBlocked(s, chi) {
			return nil, errBlocked
		}

		if d.classical != nil && d.classical(s, chi.SupportedCurves) {
			return hybridOnly, nil
		}

		d.accept(s, chi)
		if anyDomain {
			return nil, nil
		}

		if cert, err := d.getCert(chi); err == nil && cert != nil {
			return nil, nil
		}

		return noResume, nil
	}
}

// accept lets the client of chi in s: its requests get the fingerprint and
// the namespace (RememberHello), and accepted its connection.
func (d tlsDomains) accept(s *space.Space, chi *tls.ClientHelloInfo) {
	ns := s.Resource().GetNamespace()

	RememberHello(chi, ns)
	if d.accepted != nil && chi.Conn != nil {
		d.accepted(ns, network.HelloConn(chi))
	}
}

// refusingConfigs the configs a handshake fails with: unserved has no
// certificate to pick, which gives unrecognized_name; hybridOnly no group
// in common with a client that has no hybrid, which gives
// handshake_failure. An error of GetConfigForClient would give
// internal_error.
func refusingConfigs() (unserved, hybridOnly *tls.Config) {
	unserved = &tls.Config{
		MinVersion:             tls.VersionTLS13,
		SessionTicketsDisabled: true,
	}

	hybridOnly = unserved.Clone()
	hybridOnly.CurvePreferences = szhttp.TLSHybrids()

	return unserved, hybridOnly
}

// isBlocked reports whether s blocks the client of chi.
func (d tlsDomains) isBlocked(s *space.Space,
	chi *tls.ClientHelloInfo) bool {
	return d.blocked != nil && chi.Conn != nil &&
		d.blocked(s, chi.Conn.RemoteAddr())
}
