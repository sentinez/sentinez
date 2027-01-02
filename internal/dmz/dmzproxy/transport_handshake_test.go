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

package dmzproxy

import (
	"crypto/tls"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szgrpc/client/connection/connectiontest"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/blocklist"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _testDomain = "tls.example.com"

// issued a certificate of domain from a throwaway CA, and its files.
func issued(t *testing.T, domain string,
) (*tls.Certificate, connection.TLS) {
	t.Helper()

	files := connectiontest.NewCA(t).Issue(t, domain)
	cert, err := tls.LoadX509KeyPair(files.CertFile, files.KeyFile)
	require.NoError(t, err)

	return &cert, files
}

// spaceNamed the Space of namespace ns, which blocks no one.
func spaceNamed(ns string) *space.Space {
	return &space.Space{Setting: &edgepb.Setting{
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Namespace: ns},
		},
	}}
}

// servedBy the domains of getCert, terminating the TLS of _testDomain only.
func servedBy(getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error),
) tlsDomains {
	return tlsDomains{
		getCert: getCert,
		terminates: func(serverName string) (*space.Space, bool) {
			return spaceNamed(serverName), serverName == _testDomain
		},
	}
}

// servedCert servedBy the domain of cert.
func servedCert(cert *tls.Certificate) tlsDomains {
	return servedBy(func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return cert, nil
	})
}

// serveTLS accepts connections with conf until the test ends, writing one
// byte on each so the client reads its session ticket.
func serveTLS(t *testing.T, conf *tls.Config) string {
	t.Helper()

	ln, err := tls.Listen("tcp", "127.0.0.1:0", conf)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			_, _ = conn.Write([]byte{1})
			_ = conn.Close()
		}
	}()

	return ln.Addr().String()
}

// dial connects naming serverName, with the session cache of the client,
// and reports whether it resumed a session.
func dial(addr, serverName string, cache tls.ClientSessionCache,
) (bool, error) {
	conn, err := tls.Dial("tcp", addr, &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: true,
		ClientSessionCache: cache,
	})
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()

	if _, err = conn.Read(make([]byte, 1)); err != nil {
		return false, err
	}

	return conn.ConnectionState().DidResume, nil
}

func TestTLSConfigResumesWhileServed(t *testing.T) {
	cert, _ := issued(t, _testDomain)
	conf, err := newTLSConfig("", "", servedCert(cert))
	require.NoError(t, err)
	addr := serveTLS(t, conf)
	cache := tls.NewLRUClientSessionCache(1)

	_, err = dial(addr, _testDomain, cache)
	require.NoError(t, err)
	resumed, err := dial(addr, _testDomain, cache)

	require.NoError(t, err)
	assert.True(t, resumed)
}

func TestTLSConfigRefusesResumingRemovedCertificate(t *testing.T) {
	var served atomic.Pointer[tls.Certificate]
	cert, _ := issued(t, _testDomain)
	served.Store(cert)
	conf, err := newTLSConfig("", "", servedBy(
		func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return served.Load(), nil
		}))
	require.NoError(t, err)
	addr := serveTLS(t, conf)
	cache := tls.NewLRUClientSessionCache(1)
	_, err = dial(addr, _testDomain, cache)
	require.NoError(t, err)

	served.Store(nil)
	_, err = dial(addr, _testDomain, cache)

	require.ErrorContains(t, err, "unrecognized name",
		"a full handshake, without certificate")
}

func TestTLSConfigRefusesUnservedDomains(t *testing.T) {
	cert, files := issued(t, _testDomain)
	tests := []struct {
		name         string
		giveCertFile string
		giveKeyFile  string
		giveName     string
	}{
		{"unknown domain", "", "", "other.example.com"},
		{"no server name", "", "", ""},
		{"unknown with the files", files.CertFile, files.KeyFile,
			"other.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf, err := newTLSConfig(tt.giveCertFile, tt.giveKeyFile,
				servedCert(cert))
			require.NoError(t, err)
			addr := serveTLS(t, conf)

			_, err = dial(addr, tt.giveName, nil)

			require.ErrorContains(t, err, "unrecognized name")
		})
	}
}

func TestTLSConfigRefusesResumingUnservedDomain(t *testing.T) {
	_, files := issued(t, _testDomain)
	var served atomic.Bool
	served.Store(true)
	conf, err := newTLSConfig(files.CertFile, files.KeyFile, tlsDomains{
		getCert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return nil, nil
		},
		terminates: func(name string) (*space.Space, bool) {
			return spaceNamed(name), served.Load()
		},
	})
	require.NoError(t, err)
	addr := serveTLS(t, conf)
	cache := tls.NewLRUClientSessionCache(1)
	_, err = dial(addr, _testDomain, cache)
	require.NoError(t, err)

	served.Store(false)
	_, err = dial(addr, _testDomain, cache)

	require.ErrorContains(t, err, "unrecognized name",
		"a removed domain, though the certificate of the files covers it")
}

func TestTLSConfigRefusesBlockedClient(t *testing.T) {
	cert, _ := issued(t, _testDomain)
	conf, err := newTLSConfig("", "", blockedBy(cert,
		szhttp.TrustedProxies{}, time.Minute))
	require.NoError(t, err)

	_, err = dial(serveTLS(t, conf), _testDomain, nil)

	require.ErrorContains(t, err, "internal error")
}

func TestTLSConfigServesUnblockedClients(t *testing.T) {
	cert, _ := issued(t, _testDomain)
	trusted, err := szhttp.ParseTrustedProxies("127.0.0.1")
	require.NoError(t, err)

	tests := []struct {
		name        string
		giveProxies szhttp.TrustedProxies
		giveUntil   time.Duration
	}{
		{name: "block over", giveUntil: -time.Second},
		{name: "trusted proxy", giveProxies: trusted,
			giveUntil: time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf, err := newTLSConfig("", "", blockedBy(cert,
				tt.giveProxies, tt.giveUntil))
			require.NoError(t, err)

			_, err = dial(serveTLS(t, conf), _testDomain, nil)

			require.NoError(t, err)
		})
	}
}

// servedIn servedCert of cert, for the Space s alone.
func servedIn(cert *tls.Certificate, s *space.Space) tlsDomains {
	d := servedCert(cert)
	d.terminates = func(string) (*space.Space, bool) { return s, true }

	return d
}

// blockedBy servedIn a Space blocking 127.0.0.1 for until from now, unless
// it is one of proxies.
func blockedBy(cert *tls.Certificate, proxies szhttp.TrustedProxies,
	until time.Duration) tlsDomains {
	s := spaceNamed(_testDomain)
	s.Clients = blocklist.NewClients()
	s.Clients.Block("127.0.0.1", time.Now().Add(until))

	d := servedIn(cert, s)
	d.blocked = blockedPeer(proxies, func(string) {})

	return d
}

func TestTLSConfigRefusesBlockedRange(t *testing.T) {
	cert, _ := issued(t, _testDomain)
	s := spaceNamed(_testDomain)
	s.Ranges = blocklist.NewRanges(
		[]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	var refused []string
	d := servedIn(cert, s)
	d.blocked = blockedPeer(szhttp.TrustedProxies{},
		func(ns string) { refused = append(refused, ns) })
	conf, err := newTLSConfig("", "", d)
	require.NoError(t, err)

	_, err = dial(serveTLS(t, conf), _testDomain, nil)

	require.ErrorContains(t, err, "internal error")
	assert.Equal(t, []string{_testDomain}, refused)
}
