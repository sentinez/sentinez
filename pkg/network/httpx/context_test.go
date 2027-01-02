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
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestContext a context of a GET of target, answered to rec.
func newTestContext(
	t *testing.T, target string,
) (*Context, *httptest.ResponseRecorder) {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := NewContext(req, rec, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	return ctx, rec
}

func TestContextHeader(t *testing.T) {
	tests := []struct {
		name    string
		giveKey string
		want    []byte
	}{
		{name: "canonical", giveKey: "User-Agent", want: []byte("ua")},
		{name: "lower case", giveKey: "user-agent", want: []byte("ua")},
		{name: "upper case", giveKey: "USER-AGENT", want: []byte("ua")},
		{name: "missing", giveKey: "x-missing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "https://a.example.com/")
			ctx.req.Header.Set("User-Agent", "ua")

			assert.Equal(t, tt.want, ctx.Header([]byte(tt.giveKey)))
		})
	}
}

func TestContextHeaders(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/")
	ctx.req.Header = http.Header{
		"Accept": {"a", "b"},
		"Cookie": {"c"},
	}

	got := ctx.Headers()
	assert.Equal(t, map[string][][]byte{
		"Accept": {[]byte("a"), []byte("b")},
		"Cookie": {[]byte("c")},
		"Host":   {[]byte("a.example.com")},
	}, got)

	// the lists share an array: appending to one keeps the others
	got["Accept"] = append(got["Accept"], []byte("x"))
	got["Cookie"] = append(got["Cookie"], []byte("y"))
	assert.Equal(t, [][]byte{[]byte("c"), []byte("y")}, got["Cookie"])
	assert.Equal(t, [][]byte{[]byte("a"), []byte("b"), []byte("x")},
		got["Accept"])
}

//nolint:funlen
func TestQueryValue(t *testing.T) {
	tests := []struct {
		name    string
		giveRaw string
		giveKey string
		want    string
		wantOK  bool
	}{
		{name: "found", giveRaw: "a=1&b=2", giveKey: "b", want: "2",
			wantOK: true},
		{name: "first of several", giveRaw: "a=1&a=2", giveKey: "a",
			want: "1", wantOK: true},
		{name: "unescaped", giveRaw: "q=select+1%3B", giveKey: "q",
			want: "select 1;", wantOK: true},
		{name: "escaped key", giveRaw: "a%20b=1", giveKey: "a b",
			want: "1", wantOK: true},
		{name: "no value", giveRaw: "a&b=2", giveKey: "a", wantOK: true},
		{name: "semicolon kept", giveRaw: "b=1;c&b=2",
			giveKey: "b", want: "1;c", wantOK: true},
		{name: "bad escape kept", giveRaw: "a=%zz&a=2", giveKey: "a",
			want: "%zz", wantOK: true},
		{name: "escapes around a bad one", giveRaw: "a=%41+%zz%42%4",
			giveKey: "a", want: "A %zzB%4", wantOK: true},
		{name: "bad key kept", giveRaw: "%zz=1&a=3", giveKey: "%zz",
			want: "1", wantOK: true},
		{name: "empty pair", giveRaw: "&&a=1", giveKey: ""},
		{name: "missing", giveRaw: "a=1", giveKey: "b"},
		{name: "empty", giveKey: "a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := queryValue(tt.giveRaw, tt.giveKey)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)

			// url.ParseQuery agrees on a query it accepts
			if values, err := url.ParseQuery(tt.giveRaw); err == nil {
				assert.Equal(t, values.Get(tt.giveKey), got)
				assert.Equal(t, values.Has(tt.giveKey), ok)
			}

			all := queryValues(tt.giveRaw)
			assert.Equal(t, all.Get(tt.giveKey), got)
			assert.Equal(t, all.Has(tt.giveKey), ok)
		})
	}
}

func TestContextQuery(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/?a=1&q=x+y&a=2")

	assert.Equal(t, []byte("x y"), ctx.Query([]byte("q")))
	assert.Empty(t, ctx.Query([]byte("missing")))
	assert.Equal(t, map[string][][]byte{
		"a": {[]byte("1"), []byte("2")},
		"q": {[]byte("x y")},
	}, ctx.Queries())
}

func TestContextValues(t *testing.T) {
	ctx, _ := newTestContext(t,
		"https://a.example.com/?a=1&q=x+y&a=%zz&a=2;b")
	ctx.req.Header = http.Header{"X-Cmd": {"ok", "evil"}, "Accept": {"a"}}

	tests := []struct {
		name string
		give func(k []byte) [][]byte
		key  string
		want []string
	}{
		{"header", ctx.HeaderValues, "X-Cmd", []string{"ok", "evil"}},
		{"header, any case", ctx.HeaderValues, "x-cmd",
			[]string{"ok", "evil"}},
		{"header, one", ctx.HeaderValues, "Accept", []string{"a"}},
		{"header, missing", ctx.HeaderValues, "X-None", nil},
		{"query", ctx.QueryValues, "a", []string{"1", "%zz", "2;b"}},
		{"query, one", ctx.QueryValues, "q", []string{"x y"}},
		{"query, missing", ctx.QueryValues, "b", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, v := range tt.give([]byte(tt.key)) {
				got = append(got, string(v))
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestContextReleaseValues a context of the pool keeps no value of the
// request it served, nor the room of a request of many.
func TestContextReleaseValues(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/?a=1&a=2")

	kept := ctx.QueryValues([]byte("a"))
	ctx.releaseValues()
	assert.Equal(t, [][]byte{nil, nil}, kept)
	assert.Empty(t, ctx.values)

	ctx.req.URL.RawQuery = strings.Repeat("a&", _maxKeptValues+1)
	assert.Len(t, ctx.QueryValues([]byte("a")), _maxKeptValues+1)
	ctx.releaseValues()
	assert.Nil(t, ctx.values)
}

func TestContextHasHeader(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/")
	ctx.req.Header = http.Header{"Accept": {"a"}, "X-Empty": nil}

	tests := []struct {
		name    string
		giveKey string
		want    bool
	}{
		{name: "present", giveKey: "Accept", want: true},
		{name: "no value", giveKey: "X-Empty", want: true},
		{name: "lower case", giveKey: "accept", want: true},
		{name: "upper case", giveKey: "ACCEPT", want: true},
		{name: "missing", giveKey: "Cookie"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ctx.HasHeader([]byte(tt.giveKey)))
		})
	}
}

func TestContextHasQuery(t *testing.T) {
	ctx, _ := newTestContext(t,
		"https://a.example.com/?a=1&b&c%20d=2&e=%zz")

	tests := []struct {
		name    string
		giveKey string
		want    bool
	}{
		{name: "present", giveKey: "a", want: true},
		{name: "no value", giveKey: "b", want: true},
		{name: "escaped key", giveKey: "c d", want: true},
		{name: "bad value", giveKey: "e", want: true},
		{name: "missing", giveKey: "f"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, want := ctx.Queries()[tt.giveKey]
			assert.Equal(t, want, tt.want)
			assert.Equal(t, tt.want, ctx.HasQuery([]byte(tt.giveKey)))
		})
	}
}

func TestContextJSON(t *testing.T) {
	ctx, rec := newTestContext(t, "https://a.example.com/")

	err := szhttp.JSON(ctx, http.StatusForbidden, []byte(`{"a":1}`))
	require.NoError(t, err)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, httpconst.ValueAppJSON,
		rec.Header().Get(httpconst.HeaderContentType))
	assert.JSONEq(t, `{"a":1}`, rec.Body.String())
}

func TestContextStatusCode(t *testing.T) {
	tests := []struct {
		name string
		give []int
		want int
	}{
		{name: "none", want: http.StatusOK},
		{name: "written", give: []int{http.StatusNotFound},
			want: http.StatusNotFound},
		{name: "superfluous",
			give: []int{http.StatusNotFound, http.StatusInternalServerError},
			want: http.StatusNotFound},
		{name: "informational first",
			give: []int{http.StatusEarlyHints, http.StatusCreated},
			want: http.StatusCreated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "https://a.example.com/")
			for _, code := range tt.give {
				ctx.SetStatusCode(code)
			}

			assert.Equal(t, tt.want, ctx.StatusCode())
		})
	}
}

func TestContextStatusCodeImplicit(t *testing.T) {
	ctx, _ := newTestContext(t, "https://a.example.com/")

	_, _ = ctx.Response().Write([]byte("x"))
	ctx.SetStatusCode(http.StatusInternalServerError)

	assert.Equal(t, http.StatusOK, ctx.StatusCode())
}

// TestContextSetPathEndOfCurrent a path that ends the current one, as a
// route trimming its location gives, is set as any other.
func TestContextSetPathEndOfCurrent(t *testing.T) {
	tests := []struct {
		name        string
		giveURL     string
		givePath    string
		wantPath    string
		wantEscaped string
	}{
		{"same", "/api/a", "/api/a", "/api/a", "/api/a"},
		{"trimmed", "/api/a", "/a", "/a", "/a"},
		{"same encoded", "/a%2Fb", "/a%2Fb", "/a/b", "/a%2Fb"},
		{"trimmed encoded", "/api/a%2Fb", "/a%2Fb", "/a/b", "/a%2Fb"},
		{"encoding trimmed", "/a%2Fb/c", "/c", "/c", "/c"},
		{"longer", "/a", "/v1/a", "/v1/a", "/v1/a"},
		{"empty", "/a", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "http://example.com"+tt.giveURL)

			path := []byte(tt.givePath)
			ctx.SetPath(path)
			clear(path) // a buffer the caller reuses

			assert.Equal(t, tt.wantPath, string(ctx.Path()))
			assert.Equal(t, tt.wantEscaped, string(ctx.EscapedPath()))
		})
	}
}

// TestContextSetSharedHeader the values shared between requests are not
// written by a request adding to the header or setting it.
func TestContextSetSharedHeader(t *testing.T) {
	const key = "X-Forwarded-Prefix"

	shared := make([]string, 1, 4)
	shared[0] = "/api"
	ctx, _ := newTestContext(t, "http://example.com/x")

	ctx.SetSharedHeader(key, shared)
	assert.Equal(t, "/api", string(ctx.Header([]byte(key))))

	ctx.req.Header.Add(key, "/other")
	ctx.SetHeader([]byte(key), []byte("/new"))

	assert.Equal(t, "/new", string(ctx.Header([]byte(key))))
	assert.Equal(t, []string{"/api", "", "", ""}, shared[:4])
}

func TestContextSetPath(t *testing.T) {
	tests := []struct {
		name        string
		givePath    string
		wantPath    string
		wantEscaped string
	}{
		{"plain", "/a/b", "/a/b", "/a/b"},
		{"encoded slash", "/a%2Fb", "/a/b", "/a%2Fb"},
		{"encoded question mark", "/a%3Fb", "/a?b", "/a%3Fb"},
		{"encoded percent", "/100%25", "/100%", "/100%25"},
		{"space", "/a b", "/a b", "/a%20b"},
		{"invalid escape", "/a%zz", "/a%zz", "/a%25zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "http://example.com/x")

			ctx.SetPath([]byte(tt.givePath))

			assert.Equal(t, tt.wantPath, string(ctx.Path()))
			assert.Equal(t, tt.wantEscaped, string(ctx.EscapedPath()))
		})
	}
}

func TestContextTLSGroup(t *testing.T) {
	tests := []struct {
		name string
		give *tls.ConnectionState
		want tls.CurveID
	}{
		{"plain", nil, 0},
		{"tls", &tls.ConnectionState{CurveID: tls.X25519MLKEM768},
			tls.X25519MLKEM768},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "/")
			ctx.req.TLS = tt.give

			assert.Equal(t, tt.want, ctx.TLSGroup())
		})
	}
}
