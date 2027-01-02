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

package httpx

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

const _testWriteTimeout = 200 * time.Millisecond

// slowEdge serves a proxy to origin over one upstream connection, whose
// writes to the client last _testWriteTimeout at most, over TLS or, plain,
// over TCP.
func slowEdge(t *testing.T, origin http.HandlerFunc,
	plain bool) *httptest.Server {
	t.Helper()

	up := httptest.NewServer(origin)
	t.Cleanup(up.Close)
	proxy, err := NewReverseProxy(up.URL,
		network.StandardTransporter(szhttp.ReverseOptions{MaxConns: 1}))
	require.NoError(t, err)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ctx := NewContext(r, w, szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()

			ctx.resp.writeTimeout = _testWriteTimeout
			proxy.Serve(ctx)
		}))
	srv.EnableHTTP2 = true
	srv.Config.HTTP2 = &http.HTTP2Config{
		WriteByteTimeout: _testWriteTimeout,
	}
	if plain {
		srv.Config.Protocols = &http.Protocols{}
		srv.Config.Protocols.SetHTTP1(true)
		srv.Config.Protocols.SetUnencryptedHTTP2(true)
		srv.Start()
	} else {
		srv.StartTLS()
	}
	t.Cleanup(srv.Close)

	return srv
}

// stallHTTP1 asks srv for /big over HTTP/1.1, and reads nothing.
func stallHTTP1(t *testing.T, srv *httptest.Server) {
	t.Helper()

	conn, err := tls.Dial("tcp", srv.Listener.Addr().String(),
		&tls.Config{InsecureSkipVerify: true})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	_, err = io.WriteString(conn, "GET /big HTTP/1.1\r\nHost: a\r\n\r\n")
	require.NoError(t, err)
}

// stallWindow asks srv for /big over HTTP/2 without a window to send it,
// and reads what comes.
func stallWindow(t *testing.T, srv *httptest.Server) {
	t.Helper()

	conn, err := tls.Dial("tcp", srv.Listener.Addr().String(),
		&tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}})
	require.NoError(t, err)
	askHTTP2(t, conn, 0)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, conn)
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
}

// stallHTTP2 asks srv, plain, for /big over HTTP/2, and reads nothing. Over
// TLS the server would wait 5 s more, to tell the client it closes.
func stallHTTP2(t *testing.T, srv *httptest.Server) {
	t.Helper()

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	askHTTP2(t, conn, 1<<30)
}

// askHTTP2 a GET of /big on conn, the window of its stream being window.
func askHTTP2(t *testing.T, conn net.Conn, window uint32) {
	t.Helper()

	_, err := io.WriteString(conn, http2.ClientPreface)
	require.NoError(t, err)
	fr := http2.NewFramer(conn, conn)
	require.NoError(t, fr.WriteSettings(http2.Setting{
		ID: http2.SettingInitialWindowSize, Val: window}))
	require.NoError(t, fr.WriteWindowUpdate(0, 1<<30))

	var buf bytes.Buffer
	enc := hpack.NewEncoder(&buf)
	for _, f := range [][2]string{{":method", "GET"}, {":scheme", "https"},
		{":authority", "a"}, {":path", "/big"}} {
		require.NoError(t,
			enc.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]}))
	}
	require.NoError(t, fr.WriteHeaders(http2.HeadersFrameParam{
		StreamID: 1, BlockFragment: buf.Bytes(),
		EndHeaders: true, EndStream: true}))
}

// TestStalledClientFreesTheUpstream a client that stops reading its response
// holds the only connection to the upstream for a write, no more.
func TestStalledClientFreesTheUpstream(t *testing.T) {
	tests := []struct {
		name  string
		stall func(*testing.T, *httptest.Server)
		plain bool
	}{
		{"http1", stallHTTP1, false},
		{"http2, no window", stallWindow, false},
		{"http2, connection not read", stallHTTP2, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := make(chan struct{}, 1)
			srv := slowEdge(t,
				func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/big" {
						return
					}
					asked <- struct{}{}
					_, _ = w.Write(make([]byte, 32<<20))
				}, tt.plain)
			tt.stall(t, srv)
			<-asked

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet,
				srv.URL, nil)
			require.NoError(t, err)

			resp, err := srv.Client().Do(req)
			require.NoError(t, err)
			assert.NoError(t, resp.Body.Close())
		})
	}
}

// TestSlowStreamsAreNotCut the deadline is the one of a write: a response
// lasts longer, silent or read slowly.
func TestSlowStreamsAreNotCut(t *testing.T) {
	const events = 3

	srv := slowEdge(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for range events {
			_, _ = io.WriteString(w, "data: x\n\n")
			_ = http.NewResponseController(w).Flush()
			time.Sleep(2 * _testWriteTimeout)
		}
	}, false)
	h1 := &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true}}
	t.Cleanup(h1.CloseIdleConnections)

	for name, rt := range map[string]http.RoundTripper{
		"http1": h1, "http2": srv.Client().Transport,
	} {
		t.Run(name, func(t *testing.T) {
			resp, err := (&http.Client{Transport: rt}).Get(srv.URL)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(resp.Body)

			require.NoError(t, err)
			assert.Equal(t, events, strings.Count(string(body), "data: x"))
		})
	}
}

// deadlineWriter records the writes and the deadlines set.
type deadlineWriter struct {
	*httptest.ResponseRecorder
	writes    []int
	deadlines []time.Time
}

func (w *deadlineWriter) Write(b []byte) (int, error) {
	w.writes = append(w.writes, len(b))
	return w.ResponseRecorder.Write(b)
}

func (w *deadlineWriter) SetWriteDeadline(at time.Time) error {
	w.deadlines = append(w.deadlines, at)
	return nil
}

// TestLargeBodyIsWrittenInParts a body the edge holds, as a cached one, has
// the time of a write for each part, and leaves no deadline behind.
func TestLargeBodyIsWrittenInParts(t *testing.T) {
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	ctx := NewContext(httptest.NewRequest(http.MethodGet, "/", nil), w,
		szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	body := bytes.Repeat([]byte("abcd"), (2*_copyBufSize+4)/4)
	ctx.SetBody(body)

	assert.Equal(t, []int{_copyBufSize, _copyBufSize, 4}, w.writes)
	assert.Equal(t, body, w.Body.Bytes())
	assert.Equal(t, int64(len(body)), ctx.ResponseSize())
	require.Len(t, w.deadlines, 6)
	for i, at := range w.deadlines {
		assert.Equal(t, i%2 == 1, at.IsZero(), "deadline %d", i)
	}
}
