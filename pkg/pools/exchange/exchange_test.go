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

package exchange

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/szscript/exchange"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLogKeepsOneLine what a script logs of a request, e.g. its path, never
// writes a line, nor a terminal escape, of its own.
func TestLogKeepsOneLine(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)

	// the console writes to the stdout of when its level is set
	stdout := os.Stdout
	os.Stdout = w
	szlog.SetLogLevel(szlog.LevelInfo)
	os.Stdout = stdout

	ctx := httpx.NewContext(
		httptest.NewRequest(http.MethodGet, "/x%0aforged%1b[2J", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
	ex := Acquire(ctx)
	ex.Log(exchange.LevelInfo, "rules", string(ctx.Path()))
	Release(ex)
	require.NoError(t, w.Close())

	got, err := io.ReadAll(r)
	require.NoError(t, err)
	assert.Contains(t, string(got), `/x\nforged\x1b[2J`)
	assert.Equal(t, 1, strings.Count(string(got), "\n"))
}

// TestRestoreResponseHeaders checks the headers a hook set come back on a
// response that replaced them, but the ones it sets itself.
func TestRestoreResponseHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	ctx := httpx.NewContext(
		httptest.NewRequest(http.MethodGet, "/", nil), w,
		szhttp.TrustedProxies{})
	ex := Acquire(ctx)

	ex.SetResponseHeader("x-lost", "first")
	ex.SetResponseHeader("X-Lost", "last")
	ex.SetResponseHeader("X-Sent", "hook")
	assert.True(t, ctx.Varied(), "the response is the one of the request")

	// as the response of an upstream on Hertz
	clear(w.Header())
	w.Header().Set("X-Sent", "upstream")
	ex.RestoreResponseHeaders()
	assert.Equal(t, http.Header{"X-Lost": {"last"}, "X-Sent": {"upstream"}},
		w.Header())
	Release(ex)

	clear(w.Header())
	ex = Acquire(ctx)
	ex.RestoreResponseHeaders()
	assert.Empty(t, w.Header(), "the next hook of the pool has none")
	Release(ex)
}
