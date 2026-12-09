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
	proxyhz "github.com/sentinez/contrib/httphz/proxy"
	"github.com/sentinez/core/szhttp"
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
	rc := app.NewContext(0)
	rc.Request.SetRequestURI("/")
	rc.Request.Header.SetMethod(http.MethodGet)

	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	proxy.Serve(ctx)

	return rc.Response.StatusCode()
}

func TestReverseProxyBoundsAndReusesConnections(t *testing.T) {
	const (
		maxConns = 4
		requests = 32
	)

	srv, accepted := countingOrigin(t, 10*time.Millisecond)
	proxy, err := (&XServer{}).AcceptReverse(srv.URL,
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
