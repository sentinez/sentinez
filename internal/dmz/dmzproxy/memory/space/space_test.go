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
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_active = typepb.Status_STATUS_ACTIVE
	_client = "192.0.2.1"
)

// _origin the upstream of the settings of settingOf.
var _origin = &edgepb.Upstream{
	Server:   "origin.example.com",
	Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
}

// fakeProxy a proxy counting its CloseIdleConnections.
type fakeProxy struct{ closed int }

func (*fakeProxy) Serve(szhttp.Context) {}

func (p *fakeProxy) CloseIdleConnections() { p.closed++ }

func newTestBuilder() *Builder {
	return &Builder{Upstream: upstream.Maker{
		Reverse: func(string, szhttp.ReverseOptions,
		) (szhttp.ReverseProxy, error) {
			return &fakeProxy{}, nil
		},
	}}
}

// settingOf a setting of tenant with all that outlives a reload: an upstream,
// a script, a limiter of every request and a waiting room, admitting one.
func settingOf(tenant string) *edgepb.Setting {
	all := &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}}
	st := &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: tenant},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Namespace: "shop",
			Locations: []*edgepb.Location{{
				Location: "/", ProxyPass: []*edgepb.Upstream{_origin},
			}},
		}},
		Security: &edgepb.Security{Limiters: []*secpb.RateLimit{{
			Id: "srlim_1", Status: _active, Expr: all,
			TimeWindow: "1m", Timeout: "1m", MaxRequests: 1,
		}}},
		Scripting: &edgepb.Scripting{Scripts: []*edgepb.Script{{
			Id: "script_1",
			Source: "---@stage http.request/router\n" +
				"function f(c) end",
		}}},
		Delivery: &edgepb.Delivery{
			WaitingRooms: []*deliveryrulepb.WaitingRoomRule{{
				Id: "wroom_1", Status: _active, Expr: all, MaxConcurrent: 1,
			}},
		},
	}
	normalize.NormalizeEdgeSetting(st)

	return st
}

func newContext() *httpx.Context {
	return httpx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
}

func TestOf(t *testing.T) {
	s := &Space{}
	tests := []struct {
		name      string
		giveScope any
		want      *Space
	}{
		{"space", s, s},
		{"none", nil, _empty},
		{"nil space", (*Space)(nil), _empty},
		{"another type", "shop", _empty},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newContext()
			ctx.SetScope(tt.giveScope)

			assert.Same(t, tt.want, Of(ctx))
		})
	}

	assert.Same(t, _empty, Of(nil))
}

func TestNone(t *testing.T) {
	var s *Space

	assert.Nil(t, s.Resource())
	assert.NotPanics(t, func() { s.Release(nil) })
	assert.False(t, _empty.Blocked(netip.MustParseAddr(_client), time.Now()))
}

// running a Space that served: its only visitor is admitted to the room and
// _client is blocked by the limiter.
func running(t *testing.T, b *Builder, tenant string) *Space {
	t.Helper()

	s, err := b.Build(nil, nil, settingOf(tenant))
	require.NoError(t, err)
	s.Start()

	require.True(t, admits(s))
	require.True(t, s.Limiters[0].Limiter.Allow(_client))
	require.False(t, s.Limiters[0].Limiter.Allow(_client))
	require.True(t, s.Blocked(netip.MustParseAddr(_client), time.Now()))

	return s
}

func admits(s *Space) bool {
	ticket, _ := s.Rooms[0].Admit(newContext(), time.Now())

	return ticket.Admitted
}

func proxyOf(t *testing.T, s *Space) *fakeProxy {
	t.Helper()

	p, ok := s.Upstreams.Load(upstream.KeyOf(_origin))
	require.True(t, ok)
	fake, ok := p.(*fakeProxy)
	require.True(t, ok)

	return fake
}

// TestBuildTakesOver a reload loses nothing of what the namespace did so far,
// but gives nothing of it to another tenant taking the namespace.
func TestBuildTakesOver(t *testing.T) {
	tests := []struct {
		name       string
		giveTenant string
		want       bool
	}{
		{"same tenant", "tnt_1", true},
		{"another tenant", "tnt_2", false},
		{"no tenant", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTestBuilder()
			prev := running(t, b, "tnt_1")

			next, err := b.Build(prev, nil, settingOf(tt.giveTenant))
			require.NoError(t, err)
			next.Start()
			prev.Release(next)

			assert.Equal(t, tt.want, next.Blocked(
				netip.MustParseAddr(_client), time.Now()), "blocked client")
			assert.Equal(t, tt.want, !next.Limiters[0].Limiter.Allow(_client),
				"counters")
			assert.Equal(t, tt.want, !admits(next), "queue")
			assert.Equal(t, tt.want, next.Scripts[0] == prev.Scripts[0],
				"lua states")
			assert.Equal(t, tt.want, proxyOf(t, next) == proxyOf(t, prev),
				"connections")
			assert.Equal(t, tt.want, proxyOf(t, prev).closed == 0)
			assert.Zero(t, proxyOf(t, next).closed)
		})
	}
}

// TestBuildChangesNothingOfPrev a setting that is refused, or only checked,
// leaves the Space the namespace runs as it was.
func TestBuildChangesNothingOfPrev(t *testing.T) {
	bad := settingOf("tnt_1")
	bad.Security.Limiters[0].TimeWindow = "0s"
	larger := settingOf("tnt_1")
	larger.Delivery.WaitingRooms[0].MaxConcurrent = 100

	tests := []struct {
		name    string
		give    *edgepb.Setting
		wantErr bool
	}{
		{"refused", bad, true},
		{"checked", larger, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTestBuilder()
			prev := running(t, b, "tnt_1")

			draft, err := b.Build(prev, nil, tt.give)
			require.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			draft.Release(prev)

			assert.False(t, admits(prev), "the room still admits one")
			assert.False(t, prev.Limiters[0].Limiter.Allow(_client))
			assert.Zero(t, proxyOf(t, prev).closed)
		})
	}
}

// TestBuildRefusedReleasesItsProxies a setting that fails elsewhere than in
// its upstreams leaves no proxy behind.
func TestBuildRefusedReleasesItsProxies(t *testing.T) {
	made := &fakeProxy{}
	b := &Builder{Upstream: upstream.Maker{
		Reverse: func(string, szhttp.ReverseOptions,
		) (szhttp.ReverseProxy, error) {
			return made, nil
		},
	}}
	st := settingOf("tnt_1")
	st.Security.Limiters[0].TimeWindow = "0s"

	s, err := b.Build(nil, nil, st)

	require.Error(t, err)
	assert.Nil(t, s)
	assert.Equal(t, 1, made.closed)
}

// TestBuildJoinsTheErrors every part that fails is told at once.
func TestBuildJoinsTheErrors(t *testing.T) {
	st := settingOf("tnt_1")
	st.Security.Limiters[0].TimeWindow = "0s"
	st.Delivery.WaitingRooms[0].MaxConcurrent = 0
	st.Scripting.Scripts[0].Source = "function ("

	_, err := newTestBuilder().Build(nil, nil, st)

	for _, want := range []string{"rate limiter", "waiting room", "scripts"} {
		assert.ErrorContains(t, err, want)
	}
}

func scopedSetting(tenant, resource, ns string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: tenant},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: resource, Namespace: ns,
		}},
	}
}

// TestCacheScopeTellsSettingsApart settings whose ids, back to back, would
// read the same have scopes of their own.
func TestCacheScopeTellsSettingsApart(t *testing.T) {
	scope := func(tenant, resource, ns string) string {
		return string(cacheScope(scopedSetting(tenant, resource, ns)))
	}

	base := scope("t1", "r1", "shop")
	assert.Equal(t, base, scope("t1", "r1", "shop"))

	for _, other := range []string{
		scope("t2", "r1", "shop"),
		scope("t1", "r2", "shop"),
		scope("t1", "r1", "shops"),
		scope("t1r", "1", "shop"),
		scope("t", "1r1", "shop"),
	} {
		assert.NotEqual(t, base, other)
	}
}
