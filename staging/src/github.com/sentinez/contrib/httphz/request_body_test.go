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
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// echoOrigin an origin answering with the content type and the body of the
// request.
func echoOrigin(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// whole first: net/http drops the rest of a request once its
			// response is sent
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", r.Header.Get("Content-Type"))
			_, _ = w.Write(body)
		}))
	t.Cleanup(srv.Close)

	return srv.URL
}

// multipartOf a multipart body of one file of size bytes.
func multipartOf(t *testing.T, size int) (string, []byte) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("f", "a.bin")
	require.NoError(t, err)
	_, err = part.Write(bytes.Repeat([]byte("m"), size))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	return w.FormDataContentType(), buf.Bytes()
}

// _bodyLimit the BodyLimit of the server of serveBodies.
const _bodyLimit = 1024

// serveBodies serves a proxy to an echoOrigin whose Body is limited to
// _bodyLimit, and returns its address, and the bytes Body last returned.
func serveBodies(t *testing.T) (string, *atomic.Int64) {
	t.Helper()

	proxy, err := AcceptReverse(echoOrigin(t), szhttp.ReverseOptions{})
	require.NoError(t, err)

	var read atomic.Int64
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		ctx.SetBodyLimit(_bodyLimit)
		read.Store(int64(len(ctx.Body())))
		assert.Len(t, ctx.Body(), int(read.Load()), "read once")
		proxy.Serve(ctx)

		return nil
	})

	return addr, &read
}

// TestBodyIsLimited Body reads BodyLimit bytes at most, and the upstream
// still gets the whole body.
func TestBodyIsLimited(t *testing.T) {
	form, formBody := multipartOf(t, 1<<20)
	large := bytes.Repeat([]byte("b"), 1<<20)
	tests := []struct {
		name        string
		giveType    string
		giveBody    []byte
		giveChunked bool
		want        int64
	}{
		{"none", "text/plain", nil, false, 0},
		{"small", "text/plain", []byte("abc"), false, 3},
		{"equal", "text/plain", large[:_bodyLimit], false, _bodyLimit},
		{"equal chunked", "text/plain", large[:_bodyLimit], true,
			_bodyLimit},
		{"large", "text/plain", large, false, _bodyLimit},
		{"large chunked", "text/plain", large, true, _bodyLimit},
		{"multipart", form, formBody, false, _bodyLimit},
	}

	addr, read := serveBodies(t)
	for _, h2 := range []bool{false, true} {
		client := clientOf(t, "a.example.com", h2)
		for _, tt := range tests {
			name := tt.name + " h2=" + strconv.FormatBool(h2)
			t.Run(name, func(t *testing.T) {
				body := post(t, client, addr, tt.giveType, tt.giveBody,
					tt.giveChunked)

				assert.Equal(t, tt.want, read.Load())
				assert.True(t, bytes.Equal(tt.giveBody, body),
					"the upstream got %d bytes of %d", len(body),
					len(tt.giveBody))
			})
		}
	}
}

// post the body of the response to a POST of body to the edge at addr.
func post(t *testing.T, client *http.Client, addr, contentType string,
	body []byte, chunked bool) []byte {
	t.Helper()

	var r io.Reader = bytes.NewReader(body)
	if chunked {
		r = io.MultiReader(r) // of no known length
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"https://"+addr+"/", r)
	require.NoError(t, err)
	req.Header.Set("Content-Type", contentType)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return got
}

// TestRefusedBodyIsNoRequest what is left of the body of a request answered
// before its end is never read as the next request.
func TestRefusedBodyIsNoRequest(t *testing.T) {
	const smuggled = "GET /smuggled HTTP/1.1\r\nHost: a.example.com\r\n\r\n"

	tests := []struct {
		name string
		give string
	}{
		{"fixed", "Content-Length: " + strconv.Itoa(16+len(smuggled)) +
			"\r\n\r\n0123456789abcdef" + smuggled},
		{"chunked", "Transfer-Encoding: chunked\r\n\r\n" +
			strconv.FormatInt(int64(21+len(smuggled)), 16) +
			"\r\n0123456789abcdef0\r\n\r\n" + smuggled + "\r\n0\r\n\r\n"},
	}

	var requests atomic.Int32
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		requests.Add(1)
		ctx.SetBodyLimit(16)
		_ = ctx.Body()

		return szhttp.Forbidden(ctx)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests.Store(0)

			resp := postRaw(t, addr, tt.give)

			assert.Equal(t, http.StatusForbidden, resp.StatusCode)
			assert.True(t, resp.Close)
			assert.Equal(t, int32(1), requests.Load())
		})
	}
}

// postRaw sends a POST of rest, its last headers and its body, on a conn of
// its own to the edge at addr, and returns the response once the edge
// closed the conn.
func postRaw(t *testing.T, addr, rest string) *http.Response {
	t.Helper()

	conn, err := (&tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
			NextProtos:         []string{"http/1.1"},
		},
	}).DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	_, err = io.WriteString(conn,
		"POST / HTTP/1.1\r\nHost: a.example.com\r\n"+rest)
	require.NoError(t, err)

	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, nil)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	require.NoError(t, resp.Body.Close())
	_, _ = r.ReadByte() // the end of the conn

	return resp
}

// TestBodyWithoutStream a body the server did not stream is limited too.
func TestBodyWithoutStream(t *testing.T) {
	rc := app.NewContext(0)
	rc.Request.SetBody([]byte("0123456789"))

	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()
	ctx.SetBodyLimit(4)

	assert.Equal(t, "0123", string(ctx.Body()))
}

// TestHasBody checks a request with a body is told from one without, over
// HTTP/1.1 and HTTP/2, and that Body and the upstream still get it whole.
//
//nolint:funlen
func TestHasBody(t *testing.T) {
	proxy, err := AcceptReverse(echoOrigin(t), szhttp.ReverseOptions{})
	require.NoError(t, err)

	var has, again atomic.Bool
	var read atomic.Int64
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		has.Store(ctx.HasBody())
		read.Store(int64(len(ctx.Body())))
		again.Store(ctx.HasBody())
		proxy.Serve(ctx)

		return nil
	})

	tests := []struct {
		name        string
		giveMethod  string
		giveBody    string
		giveChunked bool
	}{
		{"none", http.MethodGet, "", false},
		{"length", http.MethodGet, "abc", false},
		{"chunks", http.MethodGet, "abc", true},
		{"empty", http.MethodPost, "", false},
	}

	for _, h2 := range []bool{false, true} {
		client := clientOf(t, "a.example.com", h2)
		for _, tt := range tests {
			t.Run(tt.name+" h2="+strconv.FormatBool(h2),
				func(t *testing.T) {
					got := send(t, client, addr, tt.giveMethod,
						tt.giveBody, tt.giveChunked)

					want := tt.giveBody != ""
					assert.Equal(t, want, has.Load())
					assert.Equal(t, want, again.Load(), "once read")
					assert.Equal(t, int64(len(tt.giveBody)), read.Load())
					assert.Equal(t, tt.giveBody, got)
				})
		}
	}
}

// send the body of the response to a request of method with body, of a
// declared length unless chunked, to the edge at addr.
func send(t *testing.T, client *http.Client, addr, method, body string,
	chunked bool) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method,
		"https://"+addr+"/", strings.NewReader(body))
	require.NoError(t, err)
	if chunked {
		req.ContentLength = -1
	}

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return string(got)
}
