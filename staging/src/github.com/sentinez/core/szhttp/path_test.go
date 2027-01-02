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

package szhttp

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanonicalPath(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"root", "/", "/"},
		{"plain", "/a/b", "/a/b"},
		{"directory", "/a/b/", "/a/b/"},
		{"server", "*", "*"},
		{"parent", "/x/../admin", "/admin"},
		{"escaped parent", "/x/%2e%2E/admin", "/admin"},
		{"half escaped parent", "/x/.%2e/admin", "/admin"},
		{"self", "/./a/%2e/b", "/a/b"},
		{"last parent", "/a/b/..", "/a/"},
		{"last self", "/a/.", "/a/"},
		{"above the root", "/../../a", "/a"},
		{"only parent", "/..", "/"},
		{"repeated slashes", "//a///b//", "/a/b/"},
		{"parent after repeated slashes", "/a//../b", "/b"},
		{"relative", "x/../admin", "/admin"},
		{"relative plain", "admin", "/admin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CanonicalPath([]byte(tt.give))

			assert.True(t, ok)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

// TestCanonicalPathKeepsEscapes the escapes that are no dot segment stay.
func TestCanonicalPathKeepsEscapes(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"escaped slash", "/a%2Fb"},
		{"escaped slashes", "/%2F%2fa"},
		{"dots in a name", "/..a/b../.c/..."},
		{"escaped twice", "/x/%252e%252e/a"},
		{"parameter", "/a;b=c/d;e"},
		{"dots in a parameter", "/a;../b;v=1.."},
		{"backslash in a name", `/a\b%5C.c`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CanonicalPath([]byte(tt.give))

			assert.True(t, ok)
			assert.Equal(t, tt.give, string(got))
		})
	}
}

func TestCanonicalPathRefuses(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"escaped slash after parent", "/x/..%2Fadmin"},
		{"escaped slash before parent", "/x%2f../admin"},
		{"escaped slashes around self", "/x%2F%2e%2Fadmin"},
		{"invalid escape", "/a%zz"},
		{"cut escape", "/a%2"},
		{"parent with a parameter", "/x/..;/admin"},
		{"parent with a named parameter", "/x/..;a=b/admin"},
		{"escaped parent with a parameter", "/%2e%2e;/admin"},
		{"parent with an escaped semicolon", "/x/..%3B/admin"},
		{"self with a parameter", "/.;/admin"},
		{"last parent with a parameter", "/x/..;"},
		{"escaped backslash after parent", "/x/..%5cadmin"},
		{"backslash after parent", `/x/..\admin`},
		{"backslash before parent", `/x\../admin`},
		{"backslashes around self", `/x\.%5Cadmin`},
		{"parent after a parameter and a backslash", `/x;a\../admin`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := CanonicalPath([]byte(tt.give))

			assert.False(t, ok)
		})
	}
}

func TestCanonicalPathAllocs(t *testing.T) {
	path := []byte("/b/a%2Fb/x.css")

	assert.Zero(t, testing.AllocsPerRun(100, func() {
		_, _ = CanonicalPath(path)
	}))
}

// FuzzCanonicalPath a canonical path is its own canonical form, and has no
// dot segment once decoded, whatever the escapes.
func FuzzCanonicalPath(f *testing.F) {
	for _, s := range []string{"/a/../b", "/%2e%2e/%2Fa", "a//./", "/%25",
		"/x/..;/a", "/x/..%5ca"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, give string) {
		got, ok := CanonicalPath([]byte(give))
		if !ok || len(got) == 0 || give == "*" {
			return
		}

		again, ok := CanonicalPath(got)
		require.True(t, ok)
		require.Equal(t, string(got), string(again))

		decoded, err := url.PathUnescape(string(got))
		require.NoError(t, err)
		require.NotRegexp(t, `(?s)(^|[/\\])\.\.?([/\\;]|$)`, decoded)
		require.Equal(t, byte('/'), decoded[0])
	})
}

func TestDecodePath(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"plain", "/a/b", "/a/b"},
		{"escapes", "/%61%20b/%25", "/a b/%"},
		{"once", "/%2561", "/%61"},
		{"escaped slashes", "/%2Fa%2f/b", "/a/b"},
		{"plus", "/a+b", "/a+b"},
		{"invalid", "/a%zz%2", "/a%zz%2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, string(DecodePath([]byte(tt.give))))
		})
	}
}

func TestCollapseSlashes(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"empty", "", ""},
		{"plain", "/a/b/", "/a/b/"},
		{"leading", "//a", "/a"},
		{"many", "/a///b//", "/a/b/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				string(CollapseSlashes([]byte(tt.give))))
		})
	}
}
