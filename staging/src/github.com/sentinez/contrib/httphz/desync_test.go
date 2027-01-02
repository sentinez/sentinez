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
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _segmentGap between two segments of an origin.
const _segmentGap = 50 * time.Millisecond

// answerPath answers 200 with the path of the request head.
func answerPath(head string, conn net.Conn) {
	body := "data of " + pathOf(head)
	_, _ = fmt.Fprintf(conn,
		"HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
}

// TestInterimResponses each visitor gets the final response to its own
// request, whatever comes before it.
//
//nolint:funlen
func TestInterimResponses(t *testing.T) {
	const hints = "HTTP/1.1 103 Early Hints\r\nLink: </a.css>\r\n\r\n"

	tests := []struct {
		name       string
		give       []string
		wantStatus int
	}{
		{"early hints", []string{hints}, http.StatusOK},
		{"several", []string{"HTTP/1.1 100 Continue\r\n\r\n", hints,
			"HTTP/1.1 102 Processing\r\n\r\n"}, http.StatusOK},
		{"cut in its head", []string{hints[:30], hints[30:]},
			http.StatusOK},
		{"unasked upgrade", []string{"HTTP/1.1 101 Switching Protocols" +
			"\r\nConnection: Upgrade\r\nUpgrade: x\r\n\r\n"},
			http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origin := newRawOrigin(t, func(head string, c net.Conn) bool {
				if pathOf(head) == "/alice" {
					for _, segment := range tt.give {
						_, _ = io.WriteString(c, segment)
						time.Sleep(_segmentGap)
					}
				}
				answerPath(head, c)
				return true
			})
			addr := serveProxy(t, origin.url, szhttp.ReverseOptions{})

			resp, body := askRaw(t, addr, rawGet("/alice"))
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			if tt.wantStatus == http.StatusOK {
				assert.Equal(t, "data of /alice", body)
			}
			time.Sleep(2 * _segmentGap)

			_, body = askRaw(t, addr, rawGet("/bob"))
			assert.Equal(t, "data of /bob", body)
		})
	}
}

// TestConnectIsRefused a CONNECT never reaches the upstream: its response
// would be read as the one of the next visitor.
func TestConnectIsRefused(t *testing.T) {
	origin := newRawOrigin(t, func(head string, c net.Conn) bool {
		answerPath(head, c)
		return true
	})
	addr := serveProxy(t, origin.url, szhttp.ReverseOptions{})

	for _, target := range []string{"/", "a.example.com:443"} {
		resp, _ := askRaw(t, addr, "CONNECT "+target+
			" HTTP/1.1\r\nHost: a.example.com\r\n\r\n")
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	}
	assert.Empty(t, origin.requests())
}

// serveSeen serves a proxy to an origin answering before the body, and
// returns its address, and the requests its chain saw.
func serveSeen(t *testing.T) (string, func() []string) {
	t.Helper()

	origin := newRawOrigin(t, func(head string, c net.Conn) bool {
		_, _ = io.WriteString(c,
			"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
		return !strings.Contains(head, "/early")
	})
	proxy, err := AcceptReverse(origin.url, szhttp.ReverseOptions{})
	require.NoError(t, err)

	var (
		mu   sync.Mutex
		seen []string
	)
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		mu.Lock()
		seen = append(seen, string(ctx.Method())+" "+string(ctx.Path()))
		mu.Unlock()
		proxy.Serve(ctx)

		return nil
	})

	return addr, func() []string {
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), seen...)
	}
}

// TestUnsentBodyIsNoRequest what the proxy did not send of a body is never
// read as the next request.
//
//nolint:funlen
func TestUnsentBodyIsNoRequest(t *testing.T) {
	tests := []struct {
		name    string
		giveReq string
		givePad int
		want    string
	}{
		{"origin answers early", "POST /early HTTP/1.1\r\n", 9 << 20,
			"POST /early"},
		{"connection names the length",
			"POST /p HTTP/1.1\r\nConnection: Content-Length\r\n", 8 << 10,
			"POST /p"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, seen := serveSeen(t)
			conn, r := dialRaw(t, addr)

			body := strings.Repeat("a", tt.givePad) + rawGet("/smuggled")
			var wg sync.WaitGroup
			wg.Go(func() {
				_, _ = fmt.Fprintf(conn, "%sHost: a.example.com\r\n"+
					"Content-Length: %d\r\n\r\n%s", tt.giveReq,
					len(body), body)
			})
			// the responses, until the edge closes the conn
			require.NoError(t,
				conn.SetReadDeadline(time.Now().Add(time.Second)))
			got, _ := io.ReadAll(r)
			_ = conn.Close()
			wg.Wait()

			assert.Equal(t, []string{tt.want}, seen())
			assert.Equal(t, 1, strings.Count(string(got), "HTTP/1.1 "),
				"one response")
		})
	}
}

// TestSentBodyKeepsTheConn a conn whose request was read whole serves the
// next one, its body sent upstream or not.
func TestSentBodyKeepsTheConn(t *testing.T) {
	origin := echoOrigin(t)
	proxy, err := AcceptReverse(origin, szhttp.ReverseOptions{})
	require.NoError(t, err)
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		if string(ctx.Path()) == "/refused" {
			return szhttp.Forbidden(ctx)
		}
		proxy.Serve(ctx)

		return nil
	})
	conn, r := dialRaw(t, addr)

	long := strings.Repeat("b", 64<<10)
	for _, tt := range []struct{ path, body string }{
		{"/", ""}, {"/", "abc"}, {"/", long},
		{"/refused", "abc"}, {"/refused", long}, {"/", "abc"},
	} {
		_, err := fmt.Fprintf(conn, "POST %s HTTP/1.1\r\n"+
			"Host: a.example.com\r\nContent-Length: %d\r\n\r\n%s",
			tt.path, len(tt.body), tt.body)
		require.NoError(t, err)

		resp, err := http.ReadResponse(r, nil)
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.False(t, resp.Close, "%s of %d bytes", tt.path, len(tt.body))
	}
}
