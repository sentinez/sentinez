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
	"maps"
	"slices"
	"testing"

	"github.com/sentinez/pkg/szsecurity/szseal"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// proxySetting the setting of ns proxying to server over http.
func proxySetting(ns, server string) *edgepb.Setting {
	st := upstreamSetting(nil)
	st.Ingress.Resource.Domain = ns
	upstream := st.Ingress.Resource.Locations[0].ProxyPass[0]
	upstream.Server = server
	upstream.Protocol = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP

	return st
}

// sharedOf the key of the shared proxy to target under the edge-wide
// bound.
func sharedOf(target string) sharedKey {
	return sharedKey{target: target, maxConns: _testMaxConns}
}

func closeStore(t *testing.T, namespaces ...string,
) (*Memory, *acceptServer) {
	t.Helper()

	m := newSyncStore()
	srv := newAcceptServer()
	m.proxy.maker = srv.AcceptReverse
	t.Cleanup(func() {
		for _, ns := range namespaces {
			m.proxy.rev.Delete(ns)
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
	assert.Contains(t, m.proxy.pool.shared, sharedOf(target))

	m.unload("rsrc_b", "b.example")

	assert.Equal(t, 1, proxy.closed)
	assert.Empty(t, m.proxy.pool.shared)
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
	key := sharedOf("http://new.example.com")
	assert.Equal(t, []sharedKey{key},
		slices.Collect(maps.Keys(m.proxy.pool.shared)))
	assert.Equal(t, 1, m.proxy.pool.shared[key].refs)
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
	assert.Empty(t, m.proxy.pool.shared)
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
	m, srv := upstreamStore(t, sealer)
	require.NoError(t, m.loadReverseProxy(ownSetting(t, sealer)))
	first := srv.proxies[target]

	require.NoError(t, m.loadReverseProxy(ownSetting(t, sealer)))

	assert.Equal(t, 1, first.closed)
	assert.Zero(t, srv.proxies[target].closed, "the one serving now")
	assert.Empty(t, m.proxy.pool.shared, "not shared")
}

func TestUnloadClosesTheOwnProxies(t *testing.T) {
	const target = "https://" + _upstreamServer
	sealer := newTestSealer(t)
	m, srv := upstreamStore(t, sealer)
	t.Cleanup(func() { m.route.Delete(_upstreamNs) })
	m.load("rsrc_1", ownSetting(t, sealer))
	require.True(t, loadedNs(m, _upstreamNs))

	m.unload("rsrc_1", _upstreamNs)

	assert.Equal(t, 1, srv.proxies[target].closed)
}
