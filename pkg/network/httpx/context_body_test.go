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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingReader counts the bytes read from the request body.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n

	return n, err
}

func newBodyContext(t *testing.T, body string) (*Context, *countingReader) {
	t.Helper()

	src := &countingReader{r: strings.NewReader(body)}
	req := httptest.NewRequest(http.MethodPost, "https://a.example.com/",
		io.NopCloser(src))
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	return ctx, src
}

func TestContextBody(t *testing.T) {
	tests := []struct {
		name      string
		giveBody  string
		giveLimit int64
		wantBody  string
	}{
		{name: "whole", giveBody: "a=1&b=2", wantBody: "a=1&b=2"},
		{
			name:      "capped",
			giveBody:  "0123456789",
			giveLimit: 4,
			wantBody:  "0123",
		},
		{
			name:      "under the limit",
			giveBody:  "abc",
			giveLimit: 8,
			wantBody:  "abc",
		},
		{name: "empty", giveBody: "", wantBody: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newBodyContext(t, tt.giveBody)
			ctx.SetBodyLimit(tt.giveLimit)

			assert.Equal(t, tt.wantBody, string(ctx.Body()))

			// the upstream still gets the whole body
			rest, err := io.ReadAll(ctx.Request().Body)
			require.NoError(t, err)
			assert.Equal(t, tt.giveBody, string(rest))
		})
	}
}

func TestContextBodyReadOnce(t *testing.T) {
	ctx, src := newBodyContext(t, "0123456789")
	ctx.SetBodyLimit(4)

	first := ctx.Body()
	second := ctx.Body()

	assert.Equal(t, "0123", string(second))
	assert.Same(t, &first[0], &second[0], "the body is cached")
	assert.Equal(t, 4, src.n, "only the first bytes are read")
}

func TestContextBodyNone(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	assert.Nil(t, ctx.Body())
}

// failingReader gives its bytes, then fails.
type failingReader struct{ data string }

func (f *failingReader) Read(p []byte) (int, error) {
	if f.data == "" {
		return 0, errors.New("connection reset")
	}

	n := copy(p, f.data)
	f.data = f.data[n:]

	return n, nil
}

func TestContextBodyCutShort(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://a.example.com/",
		io.NopCloser(&failingReader{data: "a=attack"}))
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	assert.Equal(t, "a=attack", string(ctx.Body()))

	// the upstream gets the same bytes, then the error
	rest, err := io.ReadAll(ctx.Request().Body)
	require.Error(t, err)
	assert.Equal(t, "a=attack", string(rest))
}

func TestContextBodyPrealloc(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://a.example.com/",
		strings.NewReader("abc"))
	req.ContentLength = 1 << 30 // declared, never sent
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	body := ctx.Body()

	assert.Equal(t, "abc", string(body))
	// _maxBodyPrealloc, rounded up to a size class: not the declared GiB
	assert.Less(t, cap(body), 2*_maxBodyPrealloc)
}

func TestContextResponseBody(t *testing.T) {
	tests := []struct {
		name        string
		giveCapture bool
		giveBody    string
		wantBody    string
	}{
		{name: "captured", giveCapture: true, giveBody: "ok", wantBody: "ok"},
		{name: "not captured", giveBody: "ok"},
		{
			name:        "too large",
			giveCapture: true,
			giveBody:    strings.Repeat("x", _maxCapturedBody+1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet,
				"https://a.example.com/", nil)
			ctx := NewContext(req, rec, szhttp.TrustedProxies{})
			t.Cleanup(func() { _ = ctx.Close() })

			if tt.giveCapture {
				ctx.CaptureResponse()
			}

			ctx.SetBody([]byte(tt.giveBody))

			assert.Equal(t, tt.wantBody, string(ctx.ResponseBody()))
			// the client gets it either way
			assert.Equal(t, tt.giveBody, rec.Body.String())
		})
	}
}

func TestContextCaptureResponseReset(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	ctx.CaptureResponse()
	require.NoError(t, ctx.Close())

	// the pooled context of the next request captures nothing
	next := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = next.Close() })
	next.SetBody([]byte("ok"))

	assert.Nil(t, next.ResponseBody())
}

// TestContextHasBody checks what tells a request has a body by its length,
// and that the upstream gets it whole.
//
//nolint:funlen
func TestContextHasBody(t *testing.T) {
	tests := []struct {
		name       string
		giveBody   string
		giveLength int64
		giveMajor  int
		want       bool
	}{
		{"none", "", 0, 1, false},
		{"length", "abc", 3, 1, true},
		{"chunks", "abc", -1, 1, true},
		{"HTTP/2, unknown", "abc", -1, 2, true},
		{"HTTP/3, none", "", -1, 3, false},
		{"HTTP/3, unknown", "abc", -1, 3, true},
		{"HTTP/3, length", "abc", 3, 3, true},
	}

	for _, tt := range tests {
		for _, readFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, read %t", tt.name, readFirst),
				func(t *testing.T) {
					ctx, _ := newBodyContext(t, tt.giveBody)
					ctx.req.ContentLength = tt.giveLength
					ctx.req.ProtoMajor = tt.giveMajor

					if readFirst {
						_ = ctx.Body()
					}

					assert.Equal(t, tt.want, ctx.HasBody())
					assert.Equal(t, tt.want, ctx.HasBody(), "again")
					assert.Equal(t, tt.giveBody, string(ctx.Body()))

					rest, err := io.ReadAll(ctx.Request().Body)
					require.NoError(t, err)
					assert.Equal(t, tt.giveBody, string(rest))
				})
		}
	}
}
