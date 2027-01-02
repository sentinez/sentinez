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

package routes

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchLocation(t *testing.T) {
	tests := []struct {
		name         string
		givePath     string
		giveLocation string
		want         bool
	}{
		{"root", "/", "/", true},
		{"root prefix", "/foo", "/", true},
		{"exact", "/api", "/api", true},
		{"sub path", "/api/x", "/api", true},
		{"no segment boundary", "/apix", "/api", false},
		{"trailing slash location", "/api/x", "/api/", true},
		{"other", "/web", "/api", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchLocation([]byte(tt.givePath), []byte(tt.giveLocation))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestJoinRewrite(t *testing.T) {
	tests := []struct {
		name        string
		giveRewrite string
		giveRest    string
		want        string
	}{
		{"root to root", "/", "", "/"},
		{"root keeps rest", "/", "foo", "/foo"},
		{"no double slash", "/", "/x", "/x"},
		{"prefix rewrite", "/v1", "/users", "/v1/users"},
		{"prefix rewrite exact", "/v1", "", "/v1"},
		{"trailing slash rewrite", "/v1/", "/users", "/v1/users"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			joinRewrite(&buf, []byte(tt.giveRewrite), []byte(tt.giveRest))
			assert.Equal(t, tt.want, buf.String())
		})
	}
}

func TestPick(t *testing.T) {
	// Sorted longest first, as Build gives them.
	routes := newRoutes("/local", "/api", "/")

	tests := []struct {
		name         string
		giveLocation string
		givePath     string
		want         string
	}{
		{"longest prefix", "", "/api/users", "/api"},
		{"root fallback", "", "/login", "/"},
		{"route to", "/local", "/login", "/local"},
		{"route to overrides prefix", "/", "/api/users", "/"},
		{"unknown route to falls back", "/nope", "/api/x", "/api"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := routes.pick(tt.giveLocation, []byte(tt.givePath))

			assert.Equal(t, tt.want, got.loc.GetLocation())
		})
	}
}

func TestPickNone(t *testing.T) {
	routes := newRoutes("/api")

	assert.Nil(t, routes.pick("", []byte("/web")))
}

// TestMatchNoneEscapesThePath the path of an unmatched route is logged with
// its error: it writes no line of its own.
func TestMatchNoneEscapesThePath(t *testing.T) {
	tests := []struct {
		name string
		give Table
	}{
		{"other location", Build(&edgepb.Resource{
			Locations: []*edgepb.Location{{
				Location:  "/api",
				ProxyPass: []*edgepb.Upstream{{Server: "http://a"}},
			}},
		})},
		{"no route", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
				"/x%0aforged%1b[2J", nil), httptest.NewRecorder(),
				szhttp.TrustedProxies{})

			_, err := tt.give.Match(ctx)

			assert.ErrorContains(t, err, `not found: "/x\nforged\x1b[2J"`)
		})
	}
}

func TestRouteUpstreamRoundRobin(t *testing.T) {
	r := newRoute(&edgepb.Location{
		Location: "/",
		ProxyPass: []*edgepb.Upstream{
			{Server: "http://a"}, {Server: "http://b"}, {Server: "http://c"},
		},
	})

	want := []string{
		"http://a", "http://b", "http://c", "http://a", "http://b",
	}

	got := make([]string, 0, len(want))
	for range want {
		target, err := r.upstream()
		require.NoError(t, err)
		got = append(got, target.Server)
	}

	assert.Equal(t, want, got)
}

func TestRouteUpstreamNone(t *testing.T) {
	r := newRoute(&edgepb.Location{Location: "/api"})

	_, err := r.upstream()

	assert.Error(t, err)
}

func TestBuildSkipsLocationWithoutUpstream(t *testing.T) {
	routes := Build(&edgepb.Resource{
		Locations: []*edgepb.Location{
			{Location: "/api"},
			{
				Location:  "/",
				ProxyPass: []*edgepb.Upstream{{Server: "http://a"}},
			},
		},
	})

	require.Len(t, routes, 1)
	assert.Equal(t, "/", routes[0].loc.GetLocation())
}

// TestBuildRoutable a route has its valid headers only, is rewritten to its
// location by default, and the longest ones come first.
func TestBuildRoutable(t *testing.T) {
	pass := []*edgepb.Upstream{{Server: "http://a"}}

	routes := Build(&edgepb.Resource{Locations: []*edgepb.Location{
		{Location: "/", ProxyPass: pass, ProxyRewrite: "/root"},
		{Location: "/api", ProxyPass: pass, ProxySetHeaders: map[string]string{
			"X-Env": "prod", "X Bad": "1",
		}},
	}})

	require.Len(t, routes, 2)
	api, root := routes[0].loc, routes[1].loc
	assert.Equal(t, "/api", api.GetLocation())
	assert.Equal(t, "/api", api.GetProxyRewrite())
	assert.Equal(t, map[string]string{"X-Env": "prod"},
		api.GetProxySetHeaders())
	assert.Equal(t, "/root", root.GetProxyRewrite())
}

func newRoutes(locations ...string) Table {
	routes := make(Table, 0, len(locations))
	for _, loc := range locations {
		routes = append(routes, newRoute(&edgepb.Location{Location: loc}))
	}

	return routes
}

func TestForwardRecordsHeaders(t *testing.T) {
	r := newRoute(&edgepb.Location{
		Location:     "/api",
		ProxyRewrite: "/",
		ProxyPass:    []*edgepb.Upstream{{Server: "origin.example.com"}},
		ProxySetHeaders: map[string]string{
			"X-Env":  "prod",
			"X-Host": "$host",
		},
	})
	req := httptest.NewRequest(http.MethodGet, "http://example.com/api/a",
		nil)
	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})

	upstream, err := forward(ctx, r)

	require.NoError(t, err)
	assert.NotEmpty(t, upstream)
	want := map[string]string{
		"X-Forwarded-Prefix": "/api",
		"X-Env":              "prod",
		"X-Host":             "example.com",
	}
	assert.Equal(t, want, econtext.Extra(ctx).GetSetHeaders())
	assert.Equal(t, "prod", req.Header.Get("X-Env"))
	assert.Equal(t, "/api", req.Header.Get("X-Forwarded-Prefix"))
}

func TestEscapedLen(t *testing.T) {
	tests := []struct {
		name        string
		giveEscaped string
		giveN       int
		want        int
	}{
		{"plain", "/api/x", 4, 4},
		{"escape after", "/api/a%2Fb", 4, 4},
		{"escape inside", "/%61pi/x", 4, 6},
		{"whole", "/%61pi", 4, 6},
		{"past end", "/a", 4, 2},
		{"repeated escaped slashes", "/%2F%2fapi/x", 4, 10},
		{"repeated slashes after", "/api%2F%2Fx", 5, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := escapedLen([]byte(tt.giveEscaped), tt.giveN)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestForwardKeepsEscapes(t *testing.T) {
	tests := []struct {
		name        string
		giveRewrite string
		givePath    string
		want        string
	}{
		{"slash", "/", "/api/projects/group%2Fname", "/projects/group%2Fname"},
		{"question mark", "/", "/api/a%3Fb", "/a%3Fb"},
		{"percent", "/", "/api/100%25", "/100%25"},
		{"prefix rewrite", "/v1", "/api/a%2Fb", "/v1/a%2Fb"},
		{"escaped location", "/", "/%61pi/a%2Fb", "/a%2Fb"},
		{"plain", "/v1", "/api/a/b", "/v1/a/b"},
		{"repeated slashes", "/", "/api/a%2F%2Fb", "/a%2F%2Fb"},
		{"repeated slashes before", "/", "/%2Fapi/a", "/a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				forwardPath(t, tt.giveRewrite, tt.givePath))
		})
	}
}

// forwardPath the request URI the upstream gets for path, of the location
// /api rewritten to rewrite.
func forwardPath(t *testing.T, rewrite, path string) string {
	t.Helper()

	r := newRoute(&edgepb.Location{
		Location:     "/api",
		ProxyRewrite: rewrite,
		ProxyPass:    []*edgepb.Upstream{{Server: "origin.example.com"}},
	})
	req := httptest.NewRequest(http.MethodGet, "http://example.com"+path,
		nil)
	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})

	_, err := forward(ctx, r)
	require.NoError(t, err)

	return req.URL.RequestURI()
}
