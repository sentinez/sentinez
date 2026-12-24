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

package httphz

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/gorilla/websocket"
	proxyhz "github.com/sentinez/contrib/httphz/proxy"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingOrigin an http origin answering after hold, so the requests sent
// together are in flight together, and counting the connections it
// accepts.
func countingOrigin(t *testing.T, hold time.Duration,
) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var accepted atomic.Int32

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(hold)
			w.WriteHeader(http.StatusNoContent)
		}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			accepted.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)

	return srv, &accepted
}

// burst serves n GETs through proxy at once, and returns the status of
// each once they are answered.
func burst(proxy szhttp.ReverseProxy, n int) []int {
	var (
		wg       sync.WaitGroup
		statuses = make([]int, n)
	)

	for i := range n {
		wg.Go(func() { statuses[i] = serve(proxy) })
	}
	wg.Wait()

	return statuses
}

// serve a GET / through proxy, and returns the status of its response.
func serve(proxy szhttp.ReverseProxy) int {
	return serveRewritten(proxy, "/", "/")
}

// serveRewritten a GET of uri through proxy, its path set to path as the
// router rewrites it, and returns the status of its response.
func serveRewritten(proxy szhttp.ReverseProxy, uri, path string) int {
	rc := app.NewContext(0)
	rc.Request.SetRequestURI(uri)
	rc.Request.Header.SetMethod(http.MethodGet)

	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	ctx.SetPath([]byte(path))
	proxy.Serve(ctx)

	return rc.Response.StatusCode()
}

func TestReverseProxyBoundsAndReusesConnections(t *testing.T) {
	const (
		maxConns = 4
		requests = 32
	)

	srv, accepted := countingOrigin(t, 10*time.Millisecond)
	proxy, err := AcceptReverse(srv.URL,
		szhttp.ReverseOptions{MaxConns: maxConns})
	require.NoError(t, err)

	statuses := burst(proxy, requests)
	first := accepted.Load()
	statuses = append(statuses, burst(proxy, requests)...)

	for _, status := range statuses {
		require.Equal(t, http.StatusNoContent, status)
	}
	assert.LessOrEqual(t, first, int32(maxConns), "bounded")
	assert.Equal(t, first, accepted.Load(),
		"the next burst reuses the idle connections")
}

func TestReverseProxyFailsPastTheConnWait(t *testing.T) {
	srv, accepted := countingOrigin(t, 200*time.Millisecond)
	proxy, err := proxyhz.NewReverseProxy(srv.URL,
		proxyhz.WithMaxConns(1),
		proxyhz.WithMaxConnWait(time.Millisecond),
	)
	require.NoError(t, err)

	statuses := burst(proxy, 2)

	assert.ElementsMatch(t,
		[]int{http.StatusNoContent, http.StatusBadGateway}, statuses,
		"the one waiting for a free connection fails")
	assert.Equal(t, int32(1), accepted.Load())
}

// newURIOrigin an unstarted origin keeping the request URI of the last
// request it answers: a websocket handshake gets the upgrade, any other
// request 204.
func newURIOrigin(t *testing.T) (*httptest.Server, *atomic.Value) {
	t.Helper()

	var (
		uri      atomic.Value
		upgrader websocket.Upgrader
	)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			uri.Store(r.RequestURI)
			if r.Header.Get(httpconst.HeaderUpgrade) == "" {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			_ = conn.Close()
		}))
	t.Cleanup(srv.Close)

	return srv, &uri
}

func TestReverseProxyKeepsEscapes(t *testing.T) {
	tests := []struct {
		name     string
		giveURI  string
		givePath string
		want     string
	}{
		{"slash", "/api/projects/group%2Fname", "/projects/group%2Fname",
			"/projects/group%2Fname"},
		{"question mark", "/api/a%3Fb", "/a%3Fb", "/a%3Fb"},
		{"percent", "/api/100%25", "/100%25", "/100%25"},
		{"query", "/api/a%2Fb?x=1", "/a%2Fb", "/a%2Fb?x=1"},
		{"plain", "/api/a/b", "/a/b", "/a/b"},
	}

	srv, uri := newURIOrigin(t)
	srv.Start()
	proxy, err := AcceptReverse(srv.URL, szhttp.ReverseOptions{})
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// location /api rewritten to /
			status := serveRewritten(proxy, tt.giveURI, tt.givePath)

			require.Equal(t, http.StatusNoContent, status)
			assert.Equal(t, tt.want, uri.Load())
		})
	}
}

// TestReverseProxyKeepsEdgeHeaders the upstream gets the headers the edge
// set, though the client names them in Connection, and not the ones of the
// client it names.
func TestReverseProxyKeepsEdgeHeaders(t *testing.T) {
	var got http.Header
	origin := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))
	t.Cleanup(origin.Close)

	proxy, err := AcceptReverse(origin.URL, szhttp.ReverseOptions{})
	require.NoError(t, err)

	rc := app.NewContext(0)
	rc.Request.SetRequestURI("/")
	rc.Request.Header.SetMethod(http.MethodGet)
	rc.Request.Header.Set("Connection", "X-Edge-Secret, X-Mine, x-real-ip")
	rc.Request.Header.Set("X-Mine", "1")

	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	// as the router sets them
	ctx.x.SetHeaders = map[string]string{
		"X-Edge-Secret": "s3cret", "X-Real-IP": "192.0.2.1",
	}
	for k, v := range ctx.x.SetHeaders {
		ctx.SetHeader([]byte(k), []byte(v))
	}
	proxy.Serve(ctx)

	assert.Equal(t, "s3cret", got.Get("X-Edge-Secret"))
	assert.Equal(t, "192.0.2.1", got.Get("X-Real-Ip"))
	assert.NotContains(t, got, "X-Mine")
	assert.NotContains(t, got, "Connection")
}
