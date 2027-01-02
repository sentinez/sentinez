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
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _headChunked = "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n"

// endless answers /stream with head, then event for ever, or once if quiet,
// and any other path as answerPath.
func endless(head, event string, quiet bool) func(string, net.Conn) bool {
	return func(req string, c net.Conn) bool {
		if pathOf(req) != "/stream" {
			answerPath(req, c)
			return true
		}

		_, err := io.WriteString(c, head+"\r\n"+event)
		if quiet {
			_, _ = io.Copy(io.Discard, c) // until the edge leaves
			return false
		}

		for err == nil {
			time.Sleep(10 * time.Millisecond)
			_, err = io.WriteString(c, event)
		}

		return false
	}
}

// TestClientLeavesAStream the upstream conn of an endless response ends with
// its client, who gets it as it comes.
//
//nolint:funlen
func TestClientLeavesAStream(t *testing.T) {
	const chunk = "9\r\ndata: x\n\n\r\n"

	tests := []struct {
		name      string
		giveHead  string
		giveEvent string
		giveQuiet bool
	}{
		{"chunked", _headChunked, chunk, false},
		{"events", _headChunked + "Content-Type: text/event-stream\r\n",
			chunk, false},
		{"quiet", _headChunked, chunk, true},
		{"length", "HTTP/1.1 200 OK\r\nContent-Length: 99999999\r\n",
			strings.Repeat("data: x\n\n", 1000), false},
		{"until the conn ends", "HTTP/1.0 200 OK\r\n", "data: x\n\n",
			false},
	}

	for _, h2 := range []bool{false, true} {
		for _, tt := range tests {
			name := tt.name + " h2=" + strconv.FormatBool(h2)
			t.Run(name, func(t *testing.T) {
				origin := newRawOrigin(t,
					endless(tt.giveHead, tt.giveEvent, tt.giveQuiet))
				addr := serveProxy(t, origin.url,
					szhttp.ReverseOptions{MaxConns: 1})
				client := clientOf(t, "a.example.com", h2)
				if h2 {
					// the conn outlives the request
					client = &http.Client{Transport: client.Transport}
				}

				readEvent(t, client, addr)

				if h2 && tt.giveQuiet {
					client.CloseIdleConnections()
				}
				assert.Eventually(t, func() bool {
					return origin.open.Load() == 0
				}, 3*time.Second, 10*time.Millisecond)

				_, body := askRaw(t, addr, rawGet("/next"))
				assert.Equal(t, "data of /next", body)
			})
		}
	}
}

// readEvent reads the first event of /stream, then leaves.
func readEvent(t *testing.T, client *http.Client, addr string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://"+addr+"/stream", nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "data: x\n", line)
}

// TestCutResponse the client of a response the upstream cut short knows it
// is not whole.
func TestCutResponse(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"chunked", _headChunked + "\r\n3\r\nabc\r\n"},
		{"length", "HTTP/1.1 200 OK\r\nContent-Length: 99999\r\n\r\n" +
			strings.Repeat("a", 20000)},
	}

	for _, h2 := range []bool{false, true} {
		for _, tt := range tests {
			name := tt.name + " h2=" + strconv.FormatBool(h2)
			t.Run(name, func(t *testing.T) {
				origin := newRawOrigin(t, func(_ string, c net.Conn) bool {
					_, _ = io.WriteString(c, tt.give)
					return false
				})
				addr := serveProxy(t, origin.url, szhttp.ReverseOptions{})

				req, err := http.NewRequestWithContext(t.Context(),
					http.MethodGet, "https://"+addr+"/", nil)
				require.NoError(t, err)
				resp, err := clientOf(t, "a.example.com", h2).Do(req)
				require.NoError(t, err)
				_, err = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()

				assert.Error(t, err)
			})
		}
	}
}

// TestStreamToHTTP10 an HTTP/1.0 client gets a body of unknown length
// without chunks.
func TestStreamToHTTP10(t *testing.T) {
	origin := newRawOrigin(t, func(_ string, c net.Conn) bool {
		_, _ = io.WriteString(c, _headChunked+
			"\r\n3\r\nabc\r\n3\r\ndef\r\n0\r\n\r\n")
		return true
	})
	addr := serveProxy(t, origin.url, szhttp.ReverseOptions{})

	resp, body := askRaw(t, addr,
		"GET / HTTP/1.0\r\nHost: a.example.com\r\n"+
			"Connection: keep-alive\r\n\r\n")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, resp.TransferEncoding)
	assert.Equal(t, "abcdef", body)
}

// TestStreamedConnIsReused the conn of a body read whole serves the next
// request.
func TestStreamedConnIsReused(t *testing.T) {
	srv, accepted := countingOrigin(t, 0)
	long := strings.Repeat("c", 100<<10)
	srv.Config.Handler = http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/long":
				w.Header().Set("Content-Length", strconv.Itoa(len(long)))
				_, _ = io.WriteString(w, long)
			case "/chunked":
				_, _ = io.WriteString(w, long)
			}
		})
	addr := serveProxy(t, srv.URL, szhttp.ReverseOptions{})

	for path, want := range map[string]string{
		"/long": long, "/chunked": long, "/empty": "",
	} {
		_, body := askRaw(t, addr, rawGet(path))
		assert.Equal(t, len(want), len(body), path)
		time.Sleep(10 * time.Millisecond) // the conn is given back
	}

	assert.Equal(t, int32(1), accepted.Load())
}

// TestResponseBodyOfAStream ResponseBody reads a streamed body up to its
// limit, and the client still gets it whole.
//
//nolint:funlen
func TestResponseBodyOfAStream(t *testing.T) {
	const large = _maxCapturedBody + 10

	chunked := func(size int) string {
		return fmt.Sprintf("%s\r\n%x\r\n%s\r\n0\r\n\r\n", _headChunked, size,
			strings.Repeat("a", size))
	}
	tests := []struct {
		name       string
		give       string
		wantStatus int
		wantBody   int
		wantKept   int
	}{
		{"small", chunked(10), http.StatusOK, 10, 10},
		{"large", chunked(large), http.StatusOK, large, 0},
		{"large of known length", fmt.Sprintf(
			"HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", large,
			strings.Repeat("a", large)), http.StatusOK, large, 0},
		{"cut short", _headChunked + "\r\nff\r\nabc",
			http.StatusBadGateway, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origin := newRawOrigin(t, func(_ string, c net.Conn) bool {
				_, _ = io.WriteString(c, tt.give)
				return false
			})
			proxy, err := AcceptReverse(origin.url,
				szhttp.ReverseOptions{})
			require.NoError(t, err)

			kept := make(chan int, 1)
			sent := make(chan int64, 1)
			addr := serveTLS(t, func(ctx szhttp.Context) error {
				proxy.Serve(ctx)
				_ = ctx.ResponseBody()
				kept <- len(ctx.ResponseBody())
				if !ctx.(*Context).OnResponseEnd(
					func(n int64) { sent <- n }) {
					sent <- ctx.ResponseSize()
				}

				return nil
			})

			resp, body := askRaw(t, addr, rawGet("/"))

			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			assert.Len(t, body, tt.wantBody)
			assert.Equal(t, tt.wantKept, <-kept)
			assert.Equal(t, int64(tt.wantBody), <-sent)
		})
	}
}

// TestOnResponseEnd the end of a streamed response comes after the handler,
// with the bytes sent.
func TestOnResponseEnd(t *testing.T) {
	origin := newRawOrigin(t, func(_ string, c net.Conn) bool {
		_, _ = io.WriteString(c, _headChunked+"\r\n3\r\nabc\r\n")
		time.Sleep(_segmentGap)
		_, _ = io.WriteString(c, "3\r\ndef\r\n0\r\n\r\n")

		return true
	})
	proxy, err := AcceptReverse(origin.url, szhttp.ReverseOptions{})
	require.NoError(t, err)

	rc := app.NewContext(0)
	rc.Request.SetRequestURI("/")
	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	proxy.Serve(ctx)

	var got []int64
	assert.True(t, ctx.OnResponseEnd(
		func(n int64) { got = append(got, n) }))
	require.NoError(t, ctx.Close())
	assert.Empty(t, got)

	assert.Equal(t, "abcdef", string(rc.Response.Body()))
	assert.Equal(t, []int64{6}, got)
}
