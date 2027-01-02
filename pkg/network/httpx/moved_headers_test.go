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
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// movedContext the context of a chunked POST as the server reads it, with a
// second Host as HTTP/2 lets through beside :authority.
func movedContext(t *testing.T) *Context {
	t.Helper()

	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(
		"POST / HTTP/1.1\r\nHost: a.example.com\r\nX-Mine: 1\r\n" +
			"Transfer-Encoding: chunked\r\nTrailer: X-B, X-A\r\n\r\n" +
			"0\r\n\r\n")))
	require.NoError(t, err)
	req.Header["Host"] = []string{"b.example.com"}

	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	return ctx
}

// TestContextMovedHeaders the headers net/http takes out of the http.Header
// are found as the others.
func TestContextMovedHeaders(t *testing.T) {
	tests := []struct{ give, want string }{
		{"Host", "a.example.com"},
		{"host", "a.example.com"},
		{"Transfer-Encoding", "chunked"},
		{"transfer-encoding", "chunked"},
		{"TRAILER", "X-A, X-B"},
		{"X-Mine", "1"},
	}

	ctx := movedContext(t)
	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			name := []byte(tt.give)

			assert.Equal(t, tt.want, string(ctx.Header(name)))
			assert.Equal(t, [][]byte{[]byte(tt.want)},
				ctx.HeaderValues(name))
			assert.True(t, ctx.HasHeader(name))
		})
	}
}

// TestContextVisitsMovedHeaders they are visited once each.
func TestContextVisitsMovedHeaders(t *testing.T) {
	want := map[string][][]byte{
		"Host":              {[]byte("a.example.com")},
		"Transfer-Encoding": {[]byte("chunked")},
		"Trailer":           {[]byte("X-A, X-B")},
		"X-Mine":            {[]byte("1")},
	}

	ctx := movedContext(t)
	got := map[string][][]byte{}
	ctx.VisitRequestHeaders(func(k, v []byte) {
		got[string(k)] = append(got[string(k)], v)
	})

	assert.Equal(t, want, got)
	assert.Equal(t, want, ctx.Headers())
}

func TestContextWithoutMovedHeaders(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/")
	ctx.req.Host = ""

	for _, name := range []string{"Host", "Transfer-Encoding", "Trailer"} {
		assert.False(t, ctx.HasHeader([]byte(name)), name)
		assert.Nil(t, ctx.Header([]byte(name)), name)
		assert.Empty(t, ctx.HeaderValues([]byte(name)), name)
	}
}
