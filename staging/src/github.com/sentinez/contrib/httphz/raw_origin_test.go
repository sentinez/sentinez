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
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/require"
)

// rawOrigin an origin answering each request with the bytes answer writes.
type rawOrigin struct {
	url string
	// answer reports whether the conn is kept.
	answer func(head string, conn net.Conn) bool
	// open the conns not closed yet.
	open atomic.Int32

	mu    sync.Mutex
	heads []string
}

// newRawOrigin starts a rawOrigin.
func newRawOrigin(t *testing.T,
	answer func(head string, conn net.Conn) bool) *rawOrigin {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	o := &rawOrigin{url: "http://" + lis.Addr().String(), answer: answer}

	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}

			t.Cleanup(func() { _ = conn.Close() })
			o.open.Add(1)
			wg.Go(func() { o.serve(conn) })
		}
	})
	t.Cleanup(wg.Wait)
	t.Cleanup(func() { _ = lis.Close() })

	return o
}

// serve answers the requests of conn.
func (o *rawOrigin) serve(conn net.Conn) {
	defer o.open.Add(-1)
	defer func() { _ = conn.Close() }()

	r := bufio.NewReader(conn)
	for {
		var head strings.Builder
		for !strings.HasSuffix(head.String(), "\r\n\r\n") {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			head.WriteString(line)
		}

		if head.String() == "0\r\n\r\n" {
			continue // the empty body hertz sends of an HTTP/2 GET
		}

		o.mu.Lock()
		o.heads = append(o.heads, head.String())
		o.mu.Unlock()

		if !o.answer(head.String(), conn) {
			return
		}
	}
}

// requests the heads of the requests so far.
func (o *rawOrigin) requests() []string {
	o.mu.Lock()
	defer o.mu.Unlock()

	return append([]string(nil), o.heads...)
}

// pathOf the path of the request head.
func pathOf(head string) string {
	return strings.Fields(head)[1]
}

// serveProxy serves a proxy to target, and returns its address.
func serveProxy(t *testing.T, target string,
	opts szhttp.ReverseOptions) string {
	t.Helper()

	proxy, err := AcceptReverse(target, opts)
	require.NoError(t, err)

	return serveTLS(t, func(ctx szhttp.Context) error {
		proxy.Serve(ctx)
		return nil
	})
}

// dialRaw an HTTP/1.1 conn to the edge at addr.
func dialRaw(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()

	conn, err := (&tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
			NextProtos:         []string{"http/1.1"},
		},
	}).DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	return conn, bufio.NewReader(conn)
}

// askRaw sends raw on a conn of its own to the edge at addr, and returns
// the response, its body read.
func askRaw(t *testing.T, addr, raw string) (*http.Response, string) {
	t.Helper()

	conn, r := dialRaw(t, addr)
	defer func() { _ = conn.Close() }()

	_, err := io.WriteString(conn, raw)
	require.NoError(t, err)

	resp, err := http.ReadResponse(r, nil)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp, string(body)
}

// rawGet a GET of path.
func rawGet(path string) string {
	return "GET " + path + " HTTP/1.1\r\nHost: a.example.com\r\n\r\n"
}
