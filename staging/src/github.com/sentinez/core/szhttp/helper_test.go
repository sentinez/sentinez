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

package szhttp

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// httpContext names the embedded Context of the fake contexts, whose
// Context method a field named Context would hide.
type httpContext = Context

// immutableContext a context whose getters return immutable strings.
type immutableContext struct{ httpContext }

func (immutableContext) ImmutableRequest() {}

// cookieContext a request with this Cookie header.
type cookieContext struct {
	httpContext
	cookie string
}

func (c cookieContext) Header([]byte) []byte { return []byte(c.cookie) }

// reusedContext a context whose getters return reused buffers.
type reusedContext struct{ httpContext }

func TestKeep(t *testing.T) {
	tests := []struct {
		name     string
		give     Request
		wantSame bool // the string is b itself, not a copy
	}{
		{"immutable request", immutableContext{}, true},
		{"reused buffers", reusedContext{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := []byte("a.example.com")

			got := Keep(tt.give, b)

			assert.Equal(t, "a.example.com", got)
			assert.Equal(t, tt.wantSame, unsafe.StringData(got) == &b[0])
		})
	}
}

// TestCookie a malformed cookie hides none of the others.
func TestCookie(t *testing.T) {
	tests := []struct {
		name   string
		give   string
		want   string
		wantOk bool
	}{
		{"alone", "sz-pass=x", "x", true},
		{"between others", "a=1; sz-pass=x; b=2", "x", true},
		{"first of two", "sz-pass=x; sz-pass=y", "x", true},
		{"quoted", `sz-pass="x"`, "x", true},
		{"empty value", "sz-pass=", "", true},
		{"after JSON", `prefs={"a":1}; sz-pass=x`, "x", true},
		{"after a flag", "flag; sz-pass=x", "x", true},
		{"after text", "name=Nguyễn; sz-pass=x", "x", true},
		{"after a bad one of its name", `sz-pass="; sz-pass=x`, "x", true},
		{"trailing semicolon", "sz-pass=x;", "x", true},
		{"no space", "flag;sz-pass=x", "x", true},
		{"none", "a=1", "", false},
		{"no header", "", "", false},
		{"malformed", "sz-pass=ễ", "", false},
		{"in another name", "xsz-pass=x; a=sz-pass=x", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Cookie(cookieContext{cookie: tt.give}, "sz-pass")

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOk, ok)
		})
	}
}
