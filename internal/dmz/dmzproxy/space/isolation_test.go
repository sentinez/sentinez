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

package space

import (
	"context"
	"crypto/tls"
	"net/netip"
	"sync"
	"testing"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdncache"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sharedSetting the setting of tenant for ns, alike for every namespace: the
// same rule, limiter, waiting room and upstream.
func sharedSetting(tenant, ns string) *edgepb.Setting {
	st := securedSetting(ns, "srule_1", "srlim_1", false)
	st.Metadata.TenantId = tenant
	st.Ingress.Resource = proxySetting(ns, "shared.example.com").
		GetIngress().GetResource()
	st.Delivery = roomSetting(ns, activeRoom(1, "")).GetDelivery()

	return st
}

// TestNamespacesShareNothing what a namespace does or becomes changes nothing
// of another one, of the same tenant or not, whose setting is the same.
func TestNamespacesShareNothing(t *testing.T) {
	const a, b, client = "a.example", "b.example", "192.0.2.1"
	addr := netip.MustParseAddr(client)

	for _, tenant := range []string{"tnt_a", "tnt_b"} {
		t.Run(tenant, func(t *testing.T) {
			r, _ := upstreamRegistry(nil)
			r.load("rsrc_a", sharedSetting("tnt_a", a))
			r.load("rsrc_b", sharedSetting(tenant, b))
			limiter := runs(r, a).Limiters[0].Limiter
			require.True(t, limiter.Allow(client))
			require.False(t, limiter.Allow(client))
			before := runs(r, b)

			assert.True(t, blocks(r, a, addr))
			assert.False(t, blocks(r, b, addr))
			assert.True(t, before.Limiters[0].Limiter.Allow(client))

			changed := sharedSetting("tnt_a", a)
			changed.Security.Secrules[0].Id = "srule_2"
			r.load("rsrc_a", changed)
			assert.Same(t, before, runs(r, b), "a is reloaded")

			require.True(t, r.unload("rsrc_a", a))
			assert.Same(t, before, runs(r, b), "a is unloaded")
			assert.False(t, loadedNs(r, a))
		})
	}
}

// TestRegistriesShareNothing two registries of a process know nothing of each
// other.
func TestRegistriesShareNothing(t *testing.T) {
	const ns = "store.example"
	one, other := newSyncRegistry(), newSyncRegistry()

	one.load("rsrc_1", securedSetting(ns, "srule_1", "srlim_1", false))

	assert.True(t, loadedNs(one, ns))
	assert.False(t, loadedNs(other, ns))

	other.load("rsrc_1", securedSetting(ns, "srule_2", "srlim_2", false))
	rule, _ := storeIds(one, ns)
	assert.Equal(t, "srule_1", rule)
}

// TestReusedNamespaceStartsAnew a namespace released by a tenant gives the
// next one nothing of what it ran.
func TestReusedNamespaceStartsAnew(t *testing.T) {
	const ns, client = "reused.example", "192.0.2.1"
	r, srv := upstreamRegistry(nil)
	r.load("rsrc_a", sharedSetting("tnt_a", ns))
	before := runs(r, ns)
	require.True(t, before.Limiters[0].Limiter.Allow(client))
	require.False(t, before.Limiters[0].Limiter.Allow(client))
	proxy := srv.proxies["http://shared.example.com"]

	require.True(t, r.unload("rsrc_a", ns))
	r.load("rsrc_b", sharedSetting("tnt_b", ns))

	assert.Equal(t, 1, proxy.closed)
	assert.NotSame(t, proxy, srv.proxies["http://shared.example.com"])
	assert.False(t, blocks(r, ns, netip.MustParseAddr(client)))
	assert.True(t, runs(r, ns).Limiters[0].Limiter.Allow(client))
}

// handshake what the handshake of ns by the client at addr reads, then its
// request.
func handshake(r *Registry, ns string, addr netip.Addr) {
	r.Passthrough(ns)
	if s, ok := r.Terminates(ns); ok {
		s.Blocked(addr, time.Now())
	}
	_, _ = r.GetCertificate(&tls.ClientHelloInfo{ServerName: ns})

	if s, ok := r.Space(ns); ok {
		s.Limiters[0].Limiter.Allow(addr.String())
	}
}

// TestCachedResponsesGoWithTheTenant the last Space of a tenant takes its
// cached responses along: unloaded, or given to another tenant.
func TestCachedResponsesGoWithTheTenant(t *testing.T) {
	r, _ := upstreamRegistry(nil)
	r.load("rsrc_a", sharedSetting("tnt_a", "a.example"))
	r.load("rsrc_b", sharedSetting("tnt_a", "b.example"))
	r.load("rsrc_c", sharedSetting("tnt_c", "c.example"))

	cached := func(tenant string) bool {
		_, ok := r.CDNCache().Get(context.Background(), []byte(tenant))
		return ok
	}
	for _, tenant := range []string{"tnt_a", "tnt_c"} {
		r.CDNCache().Set(tenant, []byte(tenant),
			&cdncache.Entry{Body: []byte("x")}, time.Minute)
	}

	r.load("rsrc_a", sharedSetting("tnt_a", "a.example"))
	assert.True(t, cached("tnt_a"), "a reload")

	require.True(t, r.unload("rsrc_a", "a.example"))
	assert.True(t, cached("tnt_a"), "b.example is left")

	r.load("rsrc_b", sharedSetting("tnt_d", "b.example"))
	assert.False(t, cached("tnt_a"), "none is left")
	assert.True(t, cached("tnt_c"), "another tenant")
	assert.Len(t, r.tenants.Sizes(), 2, "tnt_c and tnt_d")
}

// TestHandshakeWhileLoading the handshakes and the requests read the spaces
// while they are loaded and unloaded: run under the race detector.
func TestHandshakeWhileLoading(t *testing.T) {
	const ns, loads = "busy.example", 100
	r, _ := upstreamRegistry(nil)
	addr := netip.MustParseAddr("192.0.2.1")
	done := make(chan struct{})

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					handshake(r, ns, addr)
				}
			}
		})
	}

	for range loads {
		r.load("rsrc_1", sharedSetting("tnt_1", ns))
		r.load("rsrc_1", sharedSetting("tnt_1", ns))
		r.unload("rsrc_1", ns)
	}
	close(done)
	wg.Wait()

	assert.False(t, loadedNs(r, ns))
}
