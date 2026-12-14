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

package render

import (
	"bytes"
	"context"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _values the values a request may carry: plain, escaped by templ, and
// the markers themselves.
var _values = []string{
	"",
	"01JABCDEF",
	`<script>alert("x")</script>&'`,
	_markRequestId,
	"日本語",
}

func TestErrorPages(t *testing.T) {
	tests := []struct {
		name     string
		giveTmpl func(requestId string) templ.Component
		giveFn   func(dst []byte, requestId string) []byte
	}{
		{"400", BadRequest, AppendBadRequest},
		{"403", Forbidden, AppendForbidden},
		{"404", NotFound, AppendNotFound},
		{"429", TooManyRequests, AppendTooManyRequests},
		{"500", InternalError, AppendInternalError},
	}

	for _, tt := range tests {
		for _, value := range _values {
			t.Run(tt.name+"/"+value, func(t *testing.T) {
				want := renderString(t, tt.giveTmpl(value))
				assert.Equal(t, want, string(tt.giveFn(nil, value)))
			})
		}
	}
}

func TestAppendChallenge(t *testing.T) {
	tests := []struct {
		name           string
		giveChallenge  string
		giveDifficulty int
		giveAction     string
	}{
		{"plain", "abc123", 4, "/.sz/challenge"},
		{"escaped", `"><b>&'`, 12, `/a?b=1&c="d"`},
		{"unsafe action", "abc", 0, "javascript:alert(1)"},
		{"absolute action", "abc", 99, "https://example.com/x"},
		{"large difficulty", "abc", 1234, "/x"},
	}

	for _, tt := range tests {
		for _, requestId := range _values {
			t.Run(tt.name+"/"+requestId, func(t *testing.T) {
				want := renderString(t, Challenge(requestId,
					tt.giveChallenge, tt.giveDifficulty, tt.giveAction))
				got := AppendChallenge(nil, requestId, tt.giveChallenge,
					tt.giveDifficulty, tt.giveAction)
				assert.Equal(t, want, string(got))
			})
		}
	}
}

func TestAppendWaitingRoom(t *testing.T) {
	tests := []struct {
		name         string
		giveMessage  string
		givePosition int
		giveRefresh  int
	}{
		{"plain", "Server is busy, please wait...", 1, 10},
		{"escaped", `"><b>&'`, 12345, 3},
		{"marker", _markMessage, 0, 0},
		{"no message", "", 7, 60},
	}

	for _, tt := range tests {
		for _, requestId := range _values {
			t.Run(tt.name+"/"+requestId, func(t *testing.T) {
				want := renderString(t, WaitingRoom(requestId,
					tt.giveMessage, tt.givePosition, tt.giveRefresh))
				got := AppendWaitingRoom(nil, requestId, tt.giveMessage,
					tt.givePosition, tt.giveRefresh)
				assert.Equal(t, want, string(got))
			})
		}
	}
}

func TestPageAppendKeepsDst(t *testing.T) {
	got := AppendForbidden([]byte("head:"), "id")

	assert.True(t, bytes.HasPrefix(got, []byte("head:<!doctype html>")))
}

func TestCompileMissingMarker(t *testing.T) {
	_, err := Compile(Forbidden("id"), "sz-mark-none")

	require.Error(t, err)
}

func TestPageAppendAllocs(t *testing.T) {
	buf := make([]byte, 0, 32<<10)
	allocs := testing.AllocsPerRun(100, func() {
		buf = AppendChallenge(buf[:0], `<id>`, "abc", 4, "/x")
		buf = AppendForbidden(buf[:0], `<id>`)
		// from 100 on, as strconv.Itoa would allocate
		buf = AppendWaitingRoom(buf[:0], `<id>`, "Busy", 123456, 600)
	})

	assert.Zero(t, allocs)
}

func BenchmarkAppendWaitingRoom(b *testing.B) {
	buf := make([]byte, 0, 16<<10)
	for b.Loop() {
		buf = AppendWaitingRoom(buf[:0], "01JABCDEFGHJKMNPQRSTVWXYZ",
			"Server is busy, please wait...", 123456, 10)
	}
}

func BenchmarkAppendForbidden(b *testing.B) {
	buf := make([]byte, 0, 16<<10)
	for b.Loop() {
		buf = AppendForbidden(buf[:0], "01JABCDEFGHJKMNPQRSTVWXYZ")
	}
}

func BenchmarkAppendChallenge(b *testing.B) {
	buf := make([]byte, 0, 16<<10)
	for b.Loop() {
		buf = AppendChallenge(buf[:0], "01JABCDEFGHJKMNPQRSTVWXYZ",
			"0123456789abcdef0123456789abcdef", 4, "/.sz/challenge")
	}
}

func renderString(t *testing.T, c templ.Component) string {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, c.Render(context.Background(), &buf))

	return buf.String()
}
