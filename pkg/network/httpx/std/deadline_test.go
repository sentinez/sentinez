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
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _bodyTimeout = 200 * time.Millisecond

// bodyResult what the handler of newBodyServer saw.
type bodyResult struct {
	body   string
	err    error
	ctxErr error
}

// newBodyServer serves a handler that reads the body under _bodyTimeout,
// then waits for wait before it answers.
func newBodyServer(t *testing.T,
	wait time.Duration) (string, <-chan bodyResult) {
	t.Helper()
	results := make(chan bodyResult, 1)
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			withBodyDeadline(w, r, _bodyTimeout)
			b, err := io.ReadAll(r.Body)
			time.Sleep(wait)
			results <- bodyResult{string(b), err, r.Context().Err()}
		}))
	t.Cleanup(srv.Close)

	return srv.Listener.Addr().String(), results
}

// sendBody opens a connection to addr and sends a POST of len(parts)
// bytes, one part every gap.
func sendBody(t *testing.T, addr string, parts []string,
	gap time.Duration) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	size := 0
	for _, p := range parts {
		size += len(p)
	}

	_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: x\r\n"+
		"Content-Length: "+strconv.Itoa(size)+"\r\n\r\n")
	require.NoError(t, err)

	for _, p := range parts {
		time.Sleep(gap)
		_, err = io.WriteString(conn, p)
		require.NoError(t, err)
	}

	return conn
}

func TestDeadlineBody_Stalled(t *testing.T) {
	addr, results := newBodyServer(t, 0)
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	_, err = io.WriteString(conn,
		"POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 10\r\n\r\nab")
	require.NoError(t, err)

	select {
	case got := <-results:
		var netErr net.Error
		require.ErrorAs(t, got.err, &netErr)
		assert.True(t, netErr.Timeout())
	case <-time.After(5 * _bodyTimeout):
		t.Fatal("stalled body not cut")
	}
}

func TestDeadlineBody_SlowButProgressing(t *testing.T) {
	addr, results := newBodyServer(t, 0)
	// 5 gaps of half the timeout: longer than the timeout in all
	sendBody(t, addr, []string{"a", "b", "c", "d", "e"}, _bodyTimeout/2)

	got := <-results
	require.NoError(t, got.err)
	assert.Equal(t, "abcde", got.body)
}

// TestDeadlineBody_ClearedAfterBody a handler answering long after the
// body is still served.
func TestDeadlineBody_ClearedAfterBody(t *testing.T) {
	addr, results := newBodyServer(t, 3*_bodyTimeout)
	conn := sendBody(t, addr, []string{"abc"}, 0)

	got := <-results
	require.NoError(t, got.err)
	assert.NoError(t, got.ctxErr, "request cancelled after the body")

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestNewCore_Timeouts(t *testing.T) {
	core := newCore()

	assert.Equal(t, httpx.ReadHeaderTimeout, core.ReadHeaderTimeout)
	assert.Equal(t, httpx.IdleTimeout, core.IdleTimeout)
	assert.Zero(t, core.ReadTimeout)
	assert.Zero(t, core.WriteTimeout)
	assert.Equal(t, httpx.ResponseWriteTimeout,
		core.HTTP2.WriteByteTimeout)
}
