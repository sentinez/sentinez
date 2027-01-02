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

package quichttpx

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _testHeaderTimeout = 200 * time.Millisecond

// serveQuic serves fn on the engine, the headers of an HTTP/3 request having
// _testHeaderTimeout to come, and returns its address.
func serveQuic(t *testing.T, fn szhttp.RequestHandler) string {
	t.Helper()

	certs := httptest.NewTLSServer(nil)
	certs.Close()
	conf := &tls.Config{
		Certificates: certs.TLS.Certificates, MinVersion: tls.VersionTLS13,
	}
	std, err := network.StdListen("127.0.0.1:0")
	require.NoError(t, err)
	addr := std.Addr().String()
	quicLis, err := network.QuicListen(addr, network.WithTLSConfig(conf))
	require.NoError(t, err)

	srv := newServer()
	srv.h3Conns.headerTimeout = _testHeaderTimeout
	srv.Handle(fn)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.ListenAndServe(addr, szhttp.WithTLSConfig(conf),
			szhttp.WithStdListener(std), szhttp.WithQuicListener(quicLis))
	}()
	t.Cleanup(func() {
		_, _ = std.Close(), quicLis.Close()
		<-done
	})

	return addr
}

// dialH3 a QUIC connection to addr.
func dialH3(t *testing.T, addr string) *quic.Conn {
	t.Helper()

	conn, err := quic.DialAddr(t.Context(), addr, &tls.Config{
		InsecureSkipVerify: true, NextProtos: []string{http3.NextProtoH3},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.CloseWithError(0, "") })

	return conn
}

// TestHeadersHaveATimeLimit a stream whose headers do not come is reset,
// however slowly its bytes do, and its connection goes on.
func TestHeadersHaveATimeLimit(t *testing.T) {
	addr := serveQuic(t, func(ctx szhttp.Context) error {
		return szhttp.String(ctx, http.StatusOK, []byte(_served))
	})
	conn := dialH3(t, addr)
	h3 := (&http3.Transport{}).NewClientConn(conn)

	var stalled []*quic.Stream
	for range 3 {
		str, err := conn.OpenStreamSync(t.Context())
		require.NoError(t, err)
		// a HEADERS frame of 1024 bytes, one of them sent
		_, err = str.Write([]byte{0x1, 0x44, 0x00, 0x0})
		require.NoError(t, err)
		stalled = append(stalled, str)
	}

	for _, str := range stalled {
		require.NoError(t,
			str.SetReadDeadline(time.Now().Add(5*time.Second)))
		_, err := str.Read(make([]byte, 1))

		var reset *quic.StreamError
		require.ErrorAs(t, err, &reset)
		assert.Equal(t,
			quic.StreamErrorCode(http3.ErrCodeRequestIncomplete),
			reset.ErrorCode)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://"+addr, nil)
	require.NoError(t, err)
	resp, err := h3.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestHeaderTimeLimitEndsWithTheHeaders the time limit is not the one of the
// body, nor of the response.
func TestHeaderTimeLimitEndsWithTheHeaders(t *testing.T) {
	addr := serveQuic(t, func(ctx szhttp.Context) error {
		time.Sleep(2 * _testHeaderTimeout)
		return szhttp.String(ctx, http.StatusOK, ctx.Body())
	})
	in, out := io.Pipe()
	go func() {
		_, _ = io.WriteString(out, "slow ")
		time.Sleep(3 * _testHeaderTimeout)
		_, _ = io.WriteString(out, "body")
		_ = out.Close()
	}()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"https://"+addr, in)
	require.NoError(t, err)
	resp, err := transports(t)["http3"].RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)

	require.NoError(t, err)
	assert.Equal(t, "slow body", string(body))
}

func TestHeadersAreBounded(t *testing.T) {
	addr := serveQuic(t, func(ctx szhttp.Context) error {
		return szhttp.String(ctx, http.StatusOK, []byte(_served))
	})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://"+addr, nil)
	require.NoError(t, err)
	req.Header.Set("X-Large", strings.Repeat("a", _maxHeaderBytes+1))

	resp, err := transports(t)["http3"].RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.Equal(t, http.StatusRequestHeaderFieldsTooLarge,
		resp.StatusCode)
}

func TestNewServerTimeouts(t *testing.T) {
	srv := newServer()

	assert.Equal(t, httpx.ReadHeaderTimeout, srv.h3Conns.headerTimeout)
	assert.Equal(t, httpx.ReadHeaderTimeout, srv.tcp.ReadHeaderTimeout)
	assert.Equal(t, httpx.ResponseWriteTimeout,
		srv.tcp.HTTP2.WriteByteTimeout)
}

// TestReverseProxyStopsLoops an upstream that is the edge itself gets the
// request a few times, whatever the client or a setting of the edge does to
// the header that tells.
//
//nolint:funlen
func TestReverseProxyStopsLoops(t *testing.T) {
	var served atomic.Int32
	var proxy szhttp.ReverseProxy
	ready := make(chan struct{})
	addr := serveQuic(t, func(ctx szhttp.Context) error {
		<-ready
		// stops the test without the header
		if served.Add(1) > 50 {
			return szhttp.NotFound(ctx)
		}
		econtext.SetUpstreamHeader(ctx, "cdn-loop", "")
		econtext.SetUpstreamHeader(ctx, "Connection", "CDN-Loop")
		econtext.NewSharedHeader("cdn-loop", "").SetUpstream(ctx)
		proxy.Serve(ctx)

		return nil
	})

	var err error
	proxy, err = AcceptReverse("https://"+addr, szhttp.ReverseOptions{
		TLS: &tls.Config{InsecureSkipVerify: true}})
	require.NoError(t, err)
	close(ready)

	for name, rt := range transports(t) {
		t.Run(name, func(t *testing.T) {
			served.Store(0)
			ctx, cancel := context.WithTimeout(t.Context(),
				20*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet,
				"https://"+addr, nil)
			require.NoError(t, err)

			resp, err := rt.RoundTrip(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())

			assert.Equal(t, http.StatusLoopDetected, resp.StatusCode)
			assert.Equal(t, int32(szhttp.MaxLoops+1), served.Load())
		})
	}
}
