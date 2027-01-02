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

package httphz

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wsOrigin an origin echoing the messages of its websockets, and what it
// saw of them.
type wsOrigin struct {
	*httptest.Server
	// header the ones of the last handshake.
	header atomic.Value
	// opened the handshakes it got, closed the ones whose conn ended.
	opened, closed atomic.Int32
}

func newWSOrigin(t *testing.T) *wsOrigin {
	t.Helper()

	o := &wsOrigin{}
	o.Server = httptest.NewServer(o)
	t.Cleanup(o.Close)

	return o
}

// ServeHTTP implements http.Handler.
func (o *wsOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.header.Store(r.Header.Clone())
	if r.URL.Path == "/refused" {
		http.Error(w, "not here", http.StatusTeapot)
		return
	}

	upgrader := websocket.Upgrader{Subprotocols: []string{"chat"}}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	o.opened.Add(1)
	defer func() {
		_ = conn.Close()
		o.closed.Add(1)
	}()

	for {
		kind, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.WriteMessage(kind, msg)
	}
}

// serveWSProxy serves a proxy to o, setting headers as the edge does.
func serveWSProxy(t *testing.T, o *wsOrigin) string {
	t.Helper()

	return serveWSProxyWith(t, o, szhttp.ReverseOptions{MaxConns: 2})
}

// serveWSProxyWith is serveWSProxy dialing o as opts says.
func serveWSProxyWith(t *testing.T, o *wsOrigin, opts szhttp.ReverseOptions,
) string {
	t.Helper()

	proxy, err := AcceptReverse(o.URL, opts)
	require.NoError(t, err)

	return serveTLS(t, func(ctx szhttp.Context) error {
		ctx.SetHeader([]byte("X-Edge-Secret"), []byte("s3cret"))
		proxy.Serve(ctx)

		return nil
	})
}

// dialWS a websocket handshake of path with the edge at addr.
func dialWS(t *testing.T, addr, path string, header http.Header,
) (*websocket.Conn, *http.Response, error) {
	t.Helper()

	dialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		Subprotocols:     []string{"chat"},
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
		},
	}

	return dialer.DialContext(t.Context(), "wss://"+addr+path, header)
}

// TestWSReverseProxyForwardsHeaders the origin sees the headers of the
// client and of the edge, and the address of the client whatever it says.
func TestWSReverseProxyForwardsHeaders(t *testing.T) {
	origin := newWSOrigin(t)
	addr := serveWSProxy(t, origin)

	conn, _, err := dialWS(t, addr, "/ws", http.Header{
		"Authorization":   {"Bearer x"},
		"X-Forwarded-For": {"203.0.113.9"},
		"Cookie":          {"a=1; b=2"},
	})
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	got, ok := origin.header.Load().(http.Header)
	require.True(t, ok)
	assert.Equal(t, "203.0.113.9, 127.0.0.1", got.Get("X-Forwarded-For"))
	assert.Equal(t, "Bearer x", got.Get("Authorization"))
	assert.Equal(t, "s3cret", got.Get("X-Edge-Secret"))
	assert.Equal(t, "a=1; b=2", got.Get("Cookie"))
	assert.Equal(t, "https", got.Get("X-Forwarded-Proto"))
	assert.Equal(t, "chat", conn.Subprotocol())
}

// TestWSReverseProxyRelays the messages go both ways, and the conn to the
// origin ends with the one of the client, closed or cut.
func TestWSReverseProxyRelays(t *testing.T) {
	tests := []struct {
		name  string
		leave func(*websocket.Conn) error
	}{
		{"closed", func(c *websocket.Conn) error {
			return c.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure,
					""), time.Now().Add(time.Second))
		}},
		{"cut", func(c *websocket.Conn) error { return c.Close() }},
	}

	origin := newWSOrigin(t)
	addr := serveWSProxy(t, origin)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			closed := origin.closed.Load()
			conn, _, err := dialWS(t, addr, "/ws", nil)
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()

			assertEchoes(t, conn, "hello")
			assertEchoes(t, conn, strings.Repeat("m", 1<<20))

			require.NoError(t, tt.leave(conn))
			assert.Eventually(t, func() bool {
				return origin.closed.Load() == closed+1
			}, 5*time.Second, 10*time.Millisecond)
		})
	}
}

// assertEchoes asserts the origin of conn gets msg and answers it.
func assertEchoes(t *testing.T, conn *websocket.Conn, msg string) {
	t.Helper()

	require.NoError(t,
		conn.WriteMessage(websocket.TextMessage, []byte(msg)))
	_, got, err := conn.ReadMessage()
	require.NoError(t, err)
	assert.Len(t, got, len(msg))
	assert.True(t, msg == string(got))
}

// TestWSReverseProxyChecksTheHandshake a wrong handshake is answered without
// a conn to the origin.
func TestWSReverseProxyChecksTheHandshake(t *testing.T) {
	origin := newWSOrigin(t)
	client := clientOf(t, "a.example.com", false)
	addr := serveWSProxy(t, origin)

	for range 5 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
			"https://"+addr+"/ws", nil)
		require.NoError(t, err)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")

		resp, err := client.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	}

	assert.Zero(t, origin.opened.Load())
	assert.Nil(t, origin.header.Load())
}

// TestWSReverseProxyRefused the client gets what the origin refused its
// handshake with, or 502 when there is no origin.
func TestWSReverseProxyRefused(t *testing.T) {
	origin := newWSOrigin(t)
	addr := serveWSProxy(t, origin)

	_, resp, err := dialWS(t, addr, "/refused", nil)
	require.ErrorIs(t, err, websocket.ErrBadHandshake)
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, http.StatusTeapot, resp.StatusCode)
	assert.Equal(t, "not here\n", string(body))

	origin.Close()
	_, resp, err = dialWS(t, addr, "/ws", nil)
	require.ErrorIs(t, err, websocket.ErrBadHandshake)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
}
