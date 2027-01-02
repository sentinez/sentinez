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

package secure

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/tenant"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMisdirected(t *testing.T) {
	tests := []struct {
		name     string
		giveSNI  string // none: a plain conn, or no SNI
		giveHost string
		want     bool
	}{
		{"plain", "", "news.example.com", false},
		{"same domain", "news.example.com", "news.example.com", false},
		{"case and dot", "News.Example.com.", "news.example.com", false},
		{"coalesced", "badcheese.example.com", "news.example.com", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://x/", nil)
			req.TLS = &tls.ConnectionState{ServerName: tt.giveSNI}

			ctx := httpx.NewContext(req, httptest.NewRecorder(),
				szhttp.TrustedProxies{})

			assert.Equal(t, tt.want, misdirected(ctx, tt.giveHost))
		})
	}
}

func TestDomainRefusesPassthroughRequest(t *testing.T) {
	const ns = "pass.example.com"
	store := spacesOf(&edgepb.Setting{Ingress: &edgepb.Ingress{
		Resource: &edgepb.Resource{
			Namespace: ns,
			Domain:    ns,
			TlsMode:   edgepb.TlsMode_TLS_MODE_PASSTHROUGH,
		},
	}})

	rec := httptest.NewRecorder()
	ctx := httpx.NewContext(
		httptest.NewRequest(http.MethodGet, "https://"+ns+"/", nil), rec,
		szhttp.TrustedProxies{})

	next := chains.HandlerFunc(func(szhttp.Context) error {
		t.Fatal("a passthrough domain reaches no stage")
		return nil
	})

	plugin := &DomainBased{space: store.load, namespace: byDomain}
	require.NoError(t, plugin.Handle(ctx, next))
	assert.Equal(t, http.StatusMisdirectedRequest, rec.Code)
}

// spaces the Space of each namespace, as memory.Memory.Space gives them.
type spaces map[string]*space.Space

// spacesOf the spaces of settings, by their namespace.
func spacesOf(settings ...*edgepb.Setting) spaces {
	m := make(spaces, len(settings))
	for _, st := range settings {
		m[st.GetIngress().GetResource().GetNamespace()] =
			&space.Space{Setting: st}
	}

	return m
}

func (m spaces) load(ns string) (*space.Space, bool) {
	s, ok := m[ns]
	return s, ok
}

// byDomain the namespace of a host as before SZ_EDGE_DOMAIN: the host.
func byDomain(host string) (string, bool) {
	return host, true
}

func TestDomainTakesTheNamespaceOfTheHandshake(t *testing.T) {
	const ns = "hello-ns"
	store := spacesOf(&edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_hello"},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Namespace: ns, Domain: "shop.example.com",
		}},
	})

	// https: the TLS of the request names its host
	ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
		"https://shop.example.com/", nil), httptest.NewRecorder(),
		szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = ns

	plugin := &DomainBased{space: store.load,
		namespace: func(string) (string, bool) {
			t.Fatal("the handshake resolved the namespace")
			return "", false
		}}
	var got string
	next := chains.HandlerFunc(func(c szhttp.Context) error {
		got = econtext.Extra(c).GetNamespace()
		return nil
	})

	require.NoError(t, plugin.Handle(ctx, next))
	assert.Equal(t, ns, got)
}

func TestDomainRefusesAnUnknownNamespace(t *testing.T) {
	rec := httptest.NewRecorder()
	ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
		"http://unknown.example.com/", nil), rec, szhttp.TrustedProxies{})

	plugin := &DomainBased{space: spaces{}.load, namespace: byDomain}
	require.NoError(t, plugin.Handle(ctx, benchNext()))

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Nil(t, ctx.Scope())
}

// ownedSetting the setting of ns, whose tenant and resource are named id.
func ownedSetting(ns, id string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_" + id},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: "rsrc_" + id, Namespace: ns, Domain: ns,
		}},
	}
}

// TestDomainPinsTheSpace a request runs on the Space it entered until it
// ends: its namespace reloaded or unloaded meanwhile changes none of its next
// stages.
func TestDomainPinsTheSpace(t *testing.T) {
	const ns = "pin.example.com"
	store := spacesOf(ownedSetting(ns, "before"))
	before, after := store[ns], spacesOf(ownedSetting(ns, "after"))[ns]
	plugin := &DomainBased{space: store.load, namespace: byDomain}
	tests := []struct {
		name   string
		want   *space.Space
		wantId string
		change func()
	}{
		{"reloaded meanwhile", before, "rsrc_before",
			func() { store[ns] = after }},
		{"unloaded meanwhile", after, "rsrc_after",
			func() { delete(store, ns) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
				"http://"+ns+"/", nil), httptest.NewRecorder(),
				szhttp.TrustedProxies{})
			called := false

			err := plugin.Handle(ctx, chains.HandlerFunc(
				func(c szhttp.Context) error {
					called = true
					tt.change()
					assert.Same(t, tt.want, space.Of(c))
					assert.Equal(t, tt.wantId, c.ResourceId())
					return nil
				}))
			require.NoError(t, err)
			assert.True(t, called)
		})
	}
}

// serveTo runs a request of ns through plugin, then next, and returns its
// answer.
func serveTo(t *testing.T, plugin *DomainBased, ns string,
	next chains.HandlerFunc) *http.Response {
	t.Helper()

	rec := httptest.NewRecorder()
	ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
		"http://"+ns+"/", nil), rec, szhttp.TrustedProxies{})
	require.NoError(t, plugin.Handle(ctx, next))

	return rec.Result()
}

// TestDomainBoundsTheRequestsOfATenant a tenant serving all it may is
// answered 503, in every namespace of it, and no other tenant is.
func TestDomainBoundsTheRequestsOfATenant(t *testing.T) {
	const a, a2, b = "a.example.com", "a2.example.com", "b.example.com"
	store := spacesOf(ownedSetting(a, "a"), ownedSetting(a2, "a"),
		ownedSetting(b, "b"))
	full := tenant.New("tnt_a", tenant.Limits{Requests: 1})
	store[a].Tenant, store[a2].Tenant = full, full
	store[b].Tenant = tenant.New("tnt_b", tenant.Limits{Requests: 1})
	plugin := &DomainBased{space: store.load, namespace: byDomain}

	ok := func(szhttp.Context) error { return nil }
	resp := serveTo(t, plugin, a, func(szhttp.Context) error {
		for _, ns := range []string{a, a2} {
			refused := serveTo(t, plugin, ns, func(szhttp.Context) error {
				t.Error("served past the limit")
				return nil
			})
			assert.Equal(t, http.StatusServiceUnavailable,
				refused.StatusCode)
			assert.Equal(t, "1", refused.Header.Get("Retry-After"))
		}

		assert.Equal(t, http.StatusOK,
			serveTo(t, plugin, b, ok).StatusCode, "another tenant")

		return nil
	})

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, http.StatusOK, serveTo(t, plugin, a2, ok).StatusCode,
		"once it ended")
}

// TestDomainGivesThePlaceBack a request that fails, or that the reverse proxy
// cuts with a panic, holds its place no longer.
func TestDomainGivesThePlaceBack(t *testing.T) {
	const ns = "cut.example.com"
	store := spacesOf(ownedSetting(ns, "cut"))
	store[ns].Tenant = tenant.New("tnt_cut", tenant.Limits{Requests: 1})
	plugin := &DomainBased{space: store.load, namespace: byDomain}

	ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
		"http://"+ns+"/", nil), httptest.NewRecorder(),
		szhttp.TrustedProxies{})
	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		_ = plugin.Handle(ctx, chains.HandlerFunc(
			func(szhttp.Context) error { panic(http.ErrAbortHandler) }))
	})
	assert.ErrorIs(t, plugin.Handle(ctx, chains.HandlerFunc(
		func(szhttp.Context) error { return http.ErrBodyNotAllowed })),
		http.ErrBodyNotAllowed)

	resp := serveTo(t, plugin, ns, func(szhttp.Context) error { return nil })
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
