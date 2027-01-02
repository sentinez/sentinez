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

package httpx_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// edgeOf serves a proxy to origin, a stage before it setting X-Edge on the
// response, and returns its address.
func edgeOf(t *testing.T, origin http.HandlerFunc,
	stages ...func(szhttp.Context)) string {
	t.Helper()

	up := httptest.NewServer(origin)
	t.Cleanup(up.Close)
	proxy, err := httpx.NewReverseProxy(up.URL,
		network.StandardTransporter(szhttp.ReverseOptions{}))
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()

			ctx.SetResponseHeader([]byte("X-Edge"), []byte("1"))
			for _, stage := range stages {
				stage(ctx)
			}
			proxy.Serve(ctx)
		}))
	t.Cleanup(srv.Close)

	return srv.Listener.Addr().String()
}

// switchProtocol switches to whatever protocol is asked, and echoes.
func switchProtocol(w http.ResponseWriter, r *http.Request) {
	protocol := r.Header.Get("Upgrade")
	if protocol == "" {
		return
	}

	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\n"+
		"Connection: Upgrade\r\nUpgrade: %s\r\n\r\n", protocol)
	_, _ = io.Copy(conn, buf)
}

// TestReverseProxyTunnelsWebsocketOnly the requests in the tunnel of another
// protocol would skip the chain.
//
//nolint:funlen
func TestReverseProxyTunnelsWebsocketOnly(t *testing.T) {
	tests := []struct {
		name string
		give string
		want int
	}{
		{"websocket", "Upgrade: websocket\r\n", 101},
		{"any case", "Upgrade: WebSocket\r\n", 101},
		{"h2c", "Upgrade: h2c\r\n", 200},
		{"list", "Upgrade: websocket, h2c\r\n", 200},
		{"two lines", "Upgrade: websocket\r\nUpgrade: h2c\r\n", 200},
	}

	addr := edgeOf(t, switchProtocol)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := net.Dial("tcp", addr)
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()
			require.NoError(t,
				conn.SetDeadline(time.Now().Add(5*time.Second)))

			_, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: a\r\n"+
				"Connection: Upgrade\r\n"+tt.give+"\r\n")
			require.NoError(t, err)
			r := bufio.NewReader(conn)
			resp, err := http.ReadResponse(r, nil)
			require.NoError(t, err)
			require.Equal(t, tt.want, resp.StatusCode)

			if tt.want == http.StatusSwitchingProtocols {
				_, err = io.WriteString(conn, "ping\n")
				require.NoError(t, err)
				line, err := r.ReadString('\n')
				require.NoError(t, err)
				assert.Equal(t, "ping\n", line)
			}
		})
	}
}

// TestInformationalKeepsEdgeHeaders the final response after a 103 has the
// headers the edge set, as without one, held or not.
//
//nolint:funlen
func TestInformationalKeepsEdgeHeaders(t *testing.T) {
	hold := func(ctx szhttp.Context) {
		ctx.HoldResponse(func(int) szhttp.Hold { return szhttp.HoldRelease })
	}
	tests := []struct {
		name   string
		give   int
		stages []func(szhttp.Context)
	}{
		{name: "no 103"},
		{name: "one 103", give: 1},
		{name: "two 103", give: 2},
		{"held", 1, []func(szhttp.Context){hold}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := edgeOf(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Link", "</a.css>; rel=preload")
				for range tt.give {
					w.WriteHeader(http.StatusEarlyHints)
				}
				w.Header().Del("Link")
				w.Header().Set("X-Origin", "1")
				_, _ = io.WriteString(w, "ok")
			}, tt.stages...)

			resp, err := http.Get("http://" + addr)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, []string{"1"}, resp.Header["X-Edge"])
			assert.Equal(t, []string{"1"}, resp.Header["X-Origin"])
			assert.NotContains(t, resp.Header, "Link")
		})
	}
}
