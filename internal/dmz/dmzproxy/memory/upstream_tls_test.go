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
	"crypto/x509"
	"testing"
	"time"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_upstreamNs     = "mtls.example.com"
	_upstreamServer = "origin.example.com"
)

// _upstreamKey the upstream of upstreamSetting.
var _upstreamKey = upstream.Key{
	Server:   _upstreamServer,
	Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS,
}

// acceptServer a szhttp.ReverseMaker, by AcceptReverse, keeping the TLS
// config and the proxy it made last for each target.
type acceptServer struct {
	confs   map[string]*tls.Config
	proxies map[string]*closeProxy
}

func newAcceptServer() *acceptServer {
	return &acceptServer{
		confs:   map[string]*tls.Config{},
		proxies: map[string]*closeProxy{},
	}
}

func (s *acceptServer) AcceptReverse(target string,
	opts szhttp.ReverseOptions) (szhttp.ReverseProxy, error) {
	p := &closeProxy{}
	s.confs[target] = opts.TLS
	s.proxies[target] = p

	return p, nil
}

// closeProxy a proxy counting its CloseIdleConnections.
type closeProxy struct {
	closed int
}

func (*closeProxy) Serve(szhttp.Context) {}

func (p *closeProxy) CloseIdleConnections() { p.closed++ }

// upstreamSetting a setting of _upstreamNs proxying to _upstreamServer
// over https, with the upstream certificates t.
func upstreamSetting(t *edgepb.Tls) *edgepb.Setting {
	st := newSetting("tnt_1", _upstreamNs)
	st.Ingress.Tls = t
	st.Ingress.Resource.Locations = []*edgepb.Location{{
		Location: "/",
		ProxyPass: []*edgepb.Upstream{{
			Server:   _upstreamServer,
			Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS,
		}},
	}}

	return st
}

// upstreamStore a store opening the certificates with sealer, whose proxies
// the returned server makes.
func upstreamStore(sealer *seal.Sealer) (*Memory, *acceptServer) {
	m := newSyncStore()
	srv := newAcceptServer()
	m.builder.Sealer = sealer
	m.builder.Upstream.Reverse = srv.AcceptReverse

	return m, srv
}

func TestLoadWithoutUpstreamTLS(t *testing.T) {
	m, srv := upstreamStore(nil)

	m.load("rsrc_1", upstreamSetting(nil))

	conf, ok := srv.confs["https://"+_upstreamServer]
	require.True(t, ok)
	assert.Nil(t, conf, "the defaults of the transport")
	_, ok = runs(m, _upstreamNs).Upstreams.Load(_upstreamKey)
	assert.True(t, ok)
}

func TestLoadDialsWithUpstreamTLS(t *testing.T) {
	sealer := newTestSealer(t)
	ca := issue(t, caTmpl(1, "upstream root"), nil)
	root, inter, leaf := chain(t, "edge.example.com",
		time.Now().Add(time.Hour))
	m, srv := upstreamStore(sealer)

	m.load("rsrc_1", upstreamSetting(&edgepb.Tls{
		UpstreamCas: []*edgepb.Certificate{
			sealed(t, sealer, "cacrt_ca", ca, false),
		},
		UpstreamCertificates: []*edgepb.Certificate{
			sealed(t, sealer, "cacrt_root", root, false),
			sealed(t, sealer, "cacrt_inter", inter, false),
			sealed(t, sealer, "cacrt_leaf", leaf, true),
		},
	}))

	conf := srv.confs["https://"+_upstreamServer]
	require.NotNil(t, conf)
	want := x509.NewCertPool()
	want.AddCert(ca.cert)
	assert.True(t, want.Equal(conf.RootCAs), "only the upstream CA")
	require.Len(t, conf.Certificates, 1)
	assert.Equal(t, [][]byte{leaf.cert.Raw, inter.cert.Raw},
		conf.Certificates[0].Certificate, "leaf then intermediate, no root")
}

// failClosedCase upstream certificates the edge can not dial with.
type failClosedCase struct {
	name       string
	giveSealer *seal.Sealer
	giveTls    *edgepb.Tls
}

func failClosedCases(t *testing.T, sealer *seal.Sealer) []failClosedCase {
	t.Helper()

	ca := issue(t, caTmpl(1, "upstream root"), nil)
	_, _, expired := chain(t, "edge.example.com",
		time.Now().Add(-time.Hour))
	// sealed for another record: it does not open as cacrt_a
	moved := sealed(t, sealer, "cacrt_b", ca, false)
	moved.Id = "cacrt_a"
	cas := func(c ...*edgepb.Certificate) *edgepb.Tls {
		return &edgepb.Tls{UpstreamCas: c}
	}
	clients := func(c ...*edgepb.Certificate) *edgepb.Tls {
		return &edgepb.Tls{UpstreamCertificates: c}
	}

	return []failClosedCase{
		{"no data key", nil, cas(sealed(t, sealer, "cacrt_a", ca, false))},
		{"ca of another aad", sealer, cas(moved)},
		{"expired client certificate", sealer,
			clients(sealed(t, sealer, "cacrt_a", expired, true))},
		{"client certificate without key", sealer,
			clients(sealed(t, sealer, "cacrt_a", ca, false))},
	}
}

// TestLoadUpstreamTLSFailsClosed a setting whose upstream certificates fail
// is refused: its upstreams are never dialed without them.
func TestLoadUpstreamTLSFailsClosed(t *testing.T) {
	tests := failClosedCases(t, newTestSealer(t))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, srv := upstreamStore(tt.giveSealer)

			m.load("rsrc_1", upstreamSetting(tt.giveTls))

			assert.False(t, loadedNs(m, _upstreamNs))
			assert.Empty(t, srv.proxies)

			m.load("rsrc_1", upstreamSetting(nil))
			before := runs(m, _upstreamNs)
			m.load("rsrc_1", upstreamSetting(tt.giveTls))

			assert.Same(t, before, runs(m, _upstreamNs),
				"the setting it runs stays")
			assert.Zero(t, srv.proxies["https://"+_upstreamServer].closed)
		})
	}
}
