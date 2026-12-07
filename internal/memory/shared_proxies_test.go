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
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szseal"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// closeProxy a proxy counting its CloseIdleConnections.
type closeProxy struct {
	noProxy
	closed int
}

func (p *closeProxy) CloseIdleConnections() { p.closed++ }

// closeServer an szhttp.Server whose proxies are closeProxy, by target.
type closeServer struct {
	szhttp.Server
	proxies map[string]*closeProxy
}

func (s *closeServer) AcceptReverse(target string,
	_ *tls.Config) (szhttp.ReverseProxy, error) {
	p := &closeProxy{}
	s.proxies[target] = p

	return p, nil
}

// proxySetting the setting of ns proxying to server over http.
func proxySetting(ns, server string) *edgepb.Setting {
	st := newSetting("", ns)
	st.Ingress.Resource.Locations = []*edgepb.Location{{
		Location: "/",
		ProxyPass: []*edgepb.Upstream{{
			Server:   server,
			Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
		}},
	}}

	return st
}

func closeStore(t *testing.T, namespaces ...string) (*MemStore, *closeServer) {
	t.Helper()

	m := newSyncStore()
	srv := &closeServer{proxies: map[string]*closeProxy{}}
	m.server = srv
	t.Cleanup(func() {
		for _, ns := range namespaces {
			m.revProxy.Delete(ns)
			m.route.Delete(ns)
		}
	})

	return m, srv
}

func TestUnloadClosesTheSharedProxyOfItsLastNamespace(t *testing.T) {
	const target = "http://shared.example.com"
	m, srv := closeStore(t, "a.example", "b.example")
	m.load("rsrc_a", proxySetting("a.example", "shared.example.com"))
	m.load("rsrc_b", proxySetting("b.example", "shared.example.com"))
	require.Len(t, srv.proxies, 1, "one proxy, shared")
	proxy := srv.proxies[target]

	m.unload("rsrc_a", "a.example")

	assert.Zero(t, proxy.closed, "b.example still uses it")
	assert.Contains(t, m.plainProxy.proxies, target)

	m.unload("rsrc_b", "b.example")

	assert.Equal(t, 1, proxy.closed)
	assert.Empty(t, m.plainProxy.proxies)
}

func TestReloadReleasesTheSharedProxyItNoLongerUses(t *testing.T) {
	const ns = "reload-proxy.example"
	m, srv := closeStore(t, ns)
	m.load("", proxySetting(ns, "old.example.com"))
	old := srv.proxies["http://old.example.com"]

	m.load("", proxySetting(ns, "new.example.com"))
	m.load("", proxySetting(ns, "new.example.com"))

	assert.Equal(t, 1, old.closed)
	assert.Zero(t, srv.proxies["http://new.example.com"].closed,
		"kept across the reload")
	assert.Equal(t, []string{"http://new.example.com"},
		mapKeys(m.plainProxy.proxies))
	assert.Equal(t, 1, m.plainProxy.proxies["http://new.example.com"].refs)
}

func TestRejectedLoadReleasesItsSharedProxies(t *testing.T) {
	const ns = "rejected-proxy.example"
	m, srv := closeStore(t, ns)
	st := securedSetting(ns, "srule_1", "srlim_1", true)
	st.Ingress.Resource = proxySetting(ns, "x.example.com").GetIngress().
		GetResource()

	m.load("", st)

	require.False(t, loadedNs(m, ns))
	assert.Equal(t, 1, srv.proxies["http://x.example.com"].closed)
	assert.Empty(t, m.plainProxy.proxies)
}

func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	return keys
}

// ownSetting a setting of _upstreamNs dialing _upstreamServer with its
// own upstream CA, so its proxy is its own.
func ownSetting(t *testing.T, sealer *szseal.Sealer) *edgepb.Setting {
	t.Helper()

	ca := issue(t, caTmpl(1, "upstream root"), nil)

	return upstreamSetting(&edgepb.Tls{
		UpstreamCas: []*edgepb.Certificate{
			sealed(t, sealer, "cacrt_ca", ca, false),
		},
	})
}

func TestReloadClosesThePreviousOwnProxies(t *testing.T) {
	const target = "https://" + _upstreamServer
	sealer := newTestSealer(t)
	m := upstreamStore(t, sealer)
	srv := &closeServer{proxies: map[string]*closeProxy{}}
	require.NoError(t, m.LoadReverseProxy(srv, ownSetting(t, sealer)))
	first := srv.proxies[target]

	require.NoError(t, m.LoadReverseProxy(srv, ownSetting(t, sealer)))

	assert.Equal(t, 1, first.closed)
	assert.Zero(t, srv.proxies[target].closed, "the one serving now")
	assert.Empty(t, m.plainProxy.proxies, "not shared")
}

func TestUnloadClosesTheOwnProxies(t *testing.T) {
	const target = "https://" + _upstreamServer
	sealer := newTestSealer(t)
	m := upstreamStore(t, sealer)
	srv := &closeServer{proxies: map[string]*closeProxy{}}
	m.server = srv
	t.Cleanup(func() { m.route.Delete(_upstreamNs) })
	m.load("rsrc_1", ownSetting(t, sealer))
	require.True(t, loadedNs(m, _upstreamNs))

	m.unload("rsrc_1", _upstreamNs)

	assert.Equal(t, 1, srv.proxies[target].closed)
}
