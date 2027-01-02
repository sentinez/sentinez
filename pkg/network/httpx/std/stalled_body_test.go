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

package stdhttpx

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stallingBody a request body sending its parts wait apart.
type stallingBody struct {
	parts []string
	wait  time.Duration
}

func (b *stallingBody) Read(p []byte) (int, error) {
	if len(b.parts) == 0 {
		return 0, io.EOF
	}

	n := copy(p, b.parts[0])
	b.parts = b.parts[1:]
	if len(b.parts) == 0 {
		time.Sleep(b.wait)
	}

	return n, nil
}

// serveAll serves h over HTTP/1.1, HTTP/2 and HTTP/3, and returns the URL
// and a transport of each.
//
//nolint:funlen
func serveAll(t *testing.T,
	h http.Handler) map[string]func() (string, http.RoundTripper) {
	t.Helper()

	tcp := httptest.NewUnstartedServer(h)
	tcp.EnableHTTP2 = true
	tcp.StartTLS()
	t.Cleanup(tcp.Close)

	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http3.Server{Handler: h, TLSConfig: http3.ConfigureTLSConfig(
		&tls.Config{Certificates: tcp.TLS.Certificates})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(udp)
	}()

	conf := &tls.Config{InsecureSkipVerify: true}
	h3 := &http3.Transport{TLSClientConfig: conf}
	t.Cleanup(func() {
		_, _, _ = h3.Close(), srv.Close(), udp.Close()
		<-done
	})

	h1 := &http.Transport{TLSClientConfig: conf.Clone()}
	t.Cleanup(h1.CloseIdleConnections)

	return map[string]func() (string, http.RoundTripper){
		"http1": func() (string, http.RoundTripper) { return tcp.URL, h1 },
		"http2": func() (string, http.RoundTripper) {
			return tcp.URL, tcp.Client().Transport
		},
		"http3": func() (string, http.RoundTripper) {
			return "https://" + udp.LocalAddr().String(), h3
		},
	}
}

// TestStalledBodyStopsAtWhatWasJudged a body which stalls while the rules
// read it never reaches the upstream: they judged its first bytes only.
//
//nolint:funlen
func TestStalledBodyStopsAtWhatWasJudged(t *testing.T) {
	var reached atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			reached.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
		}))
	t.Cleanup(origin.Close)
	proxy, err := AcceptReverse(origin.URL, szhttp.ReverseOptions{})
	require.NoError(t, err)

	edge := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withBodyDeadline(w, r, _bodyTimeout)
		ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
		defer func() { _ = ctx.Close() }()

		assert.Equal(t, "a=1&", string(ctx.Body()))
		proxy.Serve(ctx)
	})

	for name, of := range serveAll(t, edge) {
		t.Run(name, func(t *testing.T) {
			url, rt := of()
			req, err := http.NewRequestWithContext(t.Context(),
				http.MethodPost, url, &stallingBody{
					parts: []string{"a=1&", "cmd=evil"},
					wait:  2 * _bodyTimeout,
				})
			require.NoError(t, err)
			req.ContentLength = 12

			resp, err := rt.RoundTrip(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())

			assert.Equal(t, http.StatusRequestTimeout, resp.StatusCode)
			assert.Zero(t, reached.Load(), "requests the upstream got")
		})
	}
}

// resumingBody gives its bytes after an error, as the stream of an HTTP/3
// request does once its deadline moved.
type resumingBody struct{ reads int }

func (b *resumingBody) Read(p []byte) (int, error) {
	b.reads++
	if b.reads == 1 {
		return 0, io.ErrNoProgress
	}

	return copy(p, "evil"), nil
}

func (*resumingBody) Close() error { return nil }

func TestDeadlineBody_EndsWithItsFirstError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Body = &resumingBody{}
	withBodyDeadline(httptest.NewRecorder(), req, _bodyTimeout)

	for range 2 {
		n, err := req.Body.Read(make([]byte, 8))

		assert.Zero(t, n)
		assert.ErrorIs(t, err, io.ErrNoProgress)
	}
}
