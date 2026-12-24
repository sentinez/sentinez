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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// modeSetting the setting of upstreamSetting in TLS mode, its upstream
// of protocol.
func modeSetting(mode edgepb.TlsMode,
	protocol edgepb.ProxyProtocol) *edgepb.Setting {
	st := upstreamSetting(nil)
	st.Ingress.Resource.TlsMode = mode
	st.Ingress.Resource.Locations[0].ProxyPass[0].Protocol = protocol

	return st
}

func TestLoadReverseProxyTargetOfTlsMode(t *testing.T) {
	const (
		http  = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP
		https = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS
	)

	tests := []struct {
		name         string
		giveMode     edgepb.TlsMode
		giveProtocol edgepb.ProxyProtocol
		wantTarget   string
	}{
		{"unspecified, http", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, http,
			"http://" + _upstreamServer},
		{"unspecified, https", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, https,
			"https://" + _upstreamServer},
		{"terminate", edgepb.TlsMode_TLS_MODE_TERMINATE, https,
			"http://" + _upstreamServer},
		{"re-encrypt", edgepb.TlsMode_TLS_MODE_REENCRYPT, http,
			"https://" + _upstreamServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, srv := upstreamStore(t, nil)

			err := m.loadReverseProxy(modeSetting(tt.giveMode, tt.giveProtocol))

			require.NoError(t, err)
			assert.Contains(t, srv.confs, tt.wantTarget)
			assert.Len(t, srv.confs, 1)
		})
	}
}

func TestLoadReverseProxyPassthroughHasNone(t *testing.T) {
	m, _ := upstreamStore(t, nil)
	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))

	err := m.loadReverseProxy(modeSetting(_passthrough,
		edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

	require.NoError(t, err)
	_, ok := m.proxy.rev.Load(_upstreamNs, _upstreamKey)
	assert.False(t, ok, "the previous proxy is dropped")
}

func TestLoadReverseProxySharesPlainProxies(t *testing.T) {
	m, srv := upstreamStore(t, nil)
	other := upstreamSetting(nil)
	other.Ingress.Resource.Domain = "other.example.com"
	t.Cleanup(func() { m.proxy.rev.Delete("other.example.com") })

	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))
	clear(srv.confs)
	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))
	require.NoError(t, m.loadReverseProxy(other))

	assert.Empty(t, srv.confs, "built once, then reused")
	_, ok := m.proxy.rev.Load("other.example.com", _upstreamKey)
	assert.True(t, ok)
}

// TestEachLocationDialsWithItsProtocol checks one server behind an HTTP
// and an HTTPS location, in the modes following the protocol of each
// upstream and in the ones giving them all the same.
func TestEachLocationDialsWithItsProtocol(t *testing.T) {
	const plain, secure = "http://" + _upstreamServer,
		"https://" + _upstreamServer
	tests := []struct {
		name      string
		giveMode  edgepb.TlsMode
		wantRoot  string
		wantLogin string
	}{
		{"unspecified", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, plain, secure},
		{"terminate", edgepb.TlsMode_TLS_MODE_TERMINATE, plain, plain},
		{"re-encrypt", edgepb.TlsMode_TLS_MODE_REENCRYPT, secure, secure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, srv := closeStore(t, _upstreamNs)
			st := modeSetting(tt.giveMode, _protocolHTTPS)
			login := st.Ingress.Resource.Locations[0]
			login.Location = "/login"
			st.Ingress.Resource.Locations = []*edgepb.Location{{
				Location: "/",
				ProxyPass: []*edgepb.Upstream{{
					Server: _upstreamServer, Protocol: _protocolHTTP,
				}},
			}, login}

			m.load("rsrc_1", st)

			assert.Same(t, srv.proxies[tt.wantRoot], proxyOf(t, m, "/"))
			assert.Same(t, srv.proxies[tt.wantLogin],
				proxyOf(t, m, "/login"))
		})
	}
}

// proxyOf the proxy of the request of path in _upstreamNs.
func proxyOf(t *testing.T, m *Memory, path string) szhttp.ReverseProxy {
	t.Helper()

	ctx := httpx.NewContext(
		httptest.NewRequest(http.MethodGet, "http://a"+path, nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = _upstreamNs
	target, err := m.route.Match(ctx)
	require.NoError(t, err)
	proxy, ok := m.proxy.rev.Load(_upstreamNs, target)
	require.True(t, ok)

	return proxy
}
