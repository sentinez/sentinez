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
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/hertz-contrib/http2"
	"github.com/hertz-contrib/http2/hpack"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// askH2 sends a request of method and path as they are over HTTP/2 to the
// edge at addr, and returns the status of the response.
//
//nolint:funlen
func askH2(t *testing.T, addr, method, path string) string {
	t.Helper()

	conn, err := (&tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
			NextProtos:         []string{"h2"},
		},
	}).DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	_, err = io.WriteString(conn, http2.ClientPreface)
	require.NoError(t, err)
	framer := http2.NewFramer(conn, conn)
	require.NoError(t, framer.WriteSettings())

	var buf bytes.Buffer
	enc := hpack.NewEncoder(&buf)
	for _, f := range [][2]string{{":method", method}, {":scheme", "https"},
		{":authority", "a.example.com"}, {":path", path}} {
		require.NoError(t, enc.WriteField(
			hpack.HeaderField{Name: f[0], Value: f[1]}))
	}
	require.NoError(t, framer.WriteHeaders(http2.HeadersFrameParam{
		StreamID: 1, BlockFragment: buf.Bytes(),
		EndHeaders: true, EndStream: true,
	}))

	for {
		frame, err := framer.ReadFrame()
		require.NoError(t, err)
		if h, ok := frame.(*http2.HeadersFrame); ok {
			fields, err := hpack.NewDecoder(4096, nil).
				DecodeFull(h.HeaderBlockFragment())
			require.NoError(t, err)

			return fields[0].Value
		}
	}
}

// TestRequestLineIsOne a method or a path that would be other parts of the
// request line never reaches the upstream.
func TestRequestLineIsOne(t *testing.T) {
	tests := []struct {
		name       string
		giveMethod string
		givePath   string
		want       string
		wantSent   bool
	}{
		{"plain", "GET", "/p?q=%20", "200", true},
		{"space in the method", "GET /admin HTTP/1.1", "/p", "400", false},
		{"space in the path", "GET", "/a HTTP/1.1", "400", false},
		{"tab in the path", "GET", "/a\tb", "400", false},
		{"space in the query", "GET", "/a?b c", "400", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origin := newRawOrigin(t, func(head string, c net.Conn) bool {
				answerPath(head, c)
				return true
			})
			addr := serveProxy(t, origin.url, szhttp.ReverseOptions{})

			got := askH2(t, addr, tt.giveMethod, tt.givePath)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantSent, len(origin.requests()) == 1)
		})
	}
}

// TestURI the path and the query alone, as the client sent them.
func TestURI(t *testing.T) {
	for give, want := range map[string]string{
		"/api/uri?a=1":                    "/api/uri?a=1",
		"/a%2Fb?x=%20&y":                  "/a%2Fb?x=%20&y",
		"/a":                              "/a",
		"https://a.example.com/api/u?a=1": "/api/u?a=1",
	} {
		rc := app.NewContext(0)
		rc.Request.SetRequestURI(give)
		rc.Request.Header.SetMethod(http.MethodGet)
		ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})

		got := ctx.URI()
		ctx.SetPath([]byte("/rewritten"))

		assert.Equal(t, want, string(got), "kept past SetPath")
		require.NoError(t, ctx.Close())
	}
}
