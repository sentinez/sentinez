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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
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

// proxySetting the setting of ns proxying to server over http.
func proxySetting(ns, server string) *edgepb.Setting {
	st := upstreamSetting(nil)
	st.Ingress.Resource.Domain = ns
	upstream := st.Ingress.Resource.Locations[0].ProxyPass[0]
	upstream.Server = server
	upstream.Protocol = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP

	return st
}

func TestLoadPassthroughHasNoProxy(t *testing.T) {
	r, srv := upstreamRegistry(nil)
	r.load("rsrc_1", upstreamSetting(nil))

	r.load("rsrc_1", modeSetting(_passthrough,
		edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

	_, ok := runs(r, _upstreamNs).Upstreams.Load(_upstreamKey)
	assert.False(t, ok, "the previous proxy is dropped")
	assert.Equal(t, 1, srv.proxies["https://"+_upstreamServer].closed)
}

// TestNamespacesHaveTheirOwnProxies two namespaces of one origin share no
// connection: unloading or reloading one leaves those of the other.
func TestNamespacesHaveTheirOwnProxies(t *testing.T) {
	const target = "http://shared.example.com"
	r, srv := upstreamRegistry(nil)
	r.load("rsrc_a", proxySetting("a.example", "shared.example.com"))
	a := srv.proxies[target]
	r.load("rsrc_b", proxySetting("b.example", "shared.example.com"))
	b := srv.proxies[target]
	require.NotSame(t, a, b)

	require.True(t, r.unload("rsrc_a", "a.example"))

	assert.Equal(t, 1, a.closed)
	assert.Zero(t, b.closed)

	r.load("rsrc_b", proxySetting("b.example", "shared.example.com"))
	assert.Same(t, b, srv.proxies[target], "kept across the reload")
}

func TestReloadReleasesTheProxyItNoLongerUses(t *testing.T) {
	const ns = "reload-proxy.example"
	r, srv := upstreamRegistry(nil)
	r.load("", proxySetting(ns, "old.example.com"))
	old := srv.proxies["http://old.example.com"]

	r.load("", proxySetting(ns, "new.example.com"))
	r.load("", proxySetting(ns, "new.example.com"))

	assert.Equal(t, 1, old.closed)
	assert.Zero(t, srv.proxies["http://new.example.com"].closed,
		"kept across the reload")
}

func TestRejectedLoadReleasesItsProxies(t *testing.T) {
	const ns = "rejected-proxy.example"
	r, srv := upstreamRegistry(nil)
	st := securedSetting(ns, "srule_1", "srlim_1", true)
	st.Ingress.Resource = proxySetting(ns, "x.example.com").GetIngress().
		GetResource()

	r.load("", st)

	require.False(t, loadedNs(r, ns))
	assert.Equal(t, 1, srv.proxies["http://x.example.com"].closed)
}

// ownSetting a setting of _upstreamNs dialing _upstreamServer with its
// own upstream CA.
func ownSetting(t *testing.T, sealer *seal.Sealer) *edgepb.Setting {
	t.Helper()

	ca := issue(t, caTmpl(1, "upstream root"), nil)

	return upstreamSetting(&edgepb.Tls{
		UpstreamCas: []*edgepb.Certificate{
			sealed(t, sealer, "cacrt_ca", ca, false),
		},
	})
}

func TestReloadAndUnloadCloseTheProxiesOfAnUpstreamCA(t *testing.T) {
	const target = "https://" + _upstreamServer
	sealer := newTestSealer(t)
	r, srv := upstreamRegistry(sealer)
	r.load("rsrc_1", ownSetting(t, sealer))
	first := srv.proxies[target]

	r.load("rsrc_1", ownSetting(t, sealer))

	second := srv.proxies[target]
	assert.Equal(t, 1, first.closed)
	assert.Zero(t, second.closed, "the one serving now")

	r.unload("rsrc_1", _upstreamNs)

	assert.Equal(t, 1, second.closed)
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
			r, srv := upstreamRegistry(nil)
			st := modeSetting(tt.giveMode,
				edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS)
			login := st.Ingress.Resource.Locations[0]
			login.Location = "/login"
			st.Ingress.Resource.Locations = []*edgepb.Location{{
				Location: "/",
				ProxyPass: []*edgepb.Upstream{{
					Server:   _upstreamServer,
					Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
				}},
			}, login}

			r.load("rsrc_1", st)

			assert.Same(t, srv.proxies[tt.wantRoot], proxyAt(t, r, "/"))
			assert.Same(t, srv.proxies[tt.wantLogin],
				proxyAt(t, r, "/login"))
		})
	}
}

// proxyAt the proxy of the request of path in _upstreamNs.
func proxyAt(t *testing.T, r *Registry, path string) szhttp.ReverseProxy {
	t.Helper()

	ctx := httpx.NewContext(
		httptest.NewRequest(http.MethodGet, "http://a"+path, nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
	s := runs(r, _upstreamNs)
	target, err := s.Routes.Match(ctx)
	require.NoError(t, err)
	proxy, ok := s.Upstreams.Load(target)
	require.True(t, ok)

	return proxy
}
