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

package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/scripts"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _ns = "script.example.com"

type fixture struct {
	rec    *httptest.ResponseRecorder
	ctx    *httpx.Context
	called bool
	next   chains.Handler
}

// newFixture a request of a namespace running the script source, "" for
// none.
func newFixture(t *testing.T, source string) *fixture {
	t.Helper()

	f := &fixture{rec: httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodGet, "http://"+_ns+"/api", nil)
	f.ctx = httpx.NewContext(req, f.rec, szhttp.TrustedProxies{})
	f.ctx.SetScope(spaceOf(t, source))
	f.next = chains.HandlerFunc(func(szhttp.Context) error {
		f.called = true

		return nil
	})

	return f
}

// spaceOf a Space running the script source, "" for none.
func spaceOf(tb testing.TB, source string) *space.Space {
	tb.Helper()

	if source == "" {
		return &space.Space{}
	}

	programs, err := scripts.Build(nil, []*edgepb.Script{
		{Id: "s1", Source: source},
	})
	require.NoError(tb, err)

	return &space.Space{Scripts: programs}
}

func TestWrapSkipsStagesWithoutHooks(t *testing.T) {
	next := chains.HandlerFunc(func(szhttp.Context) error { return nil })

	ids := []string{"tracing", "logging", "domain"}
	for _, id := range ids {
		wrapped := wrapHooks(id, next)
		assert.IsType(t, next, wrapped, id)
	}
}

func TestBeforeRespondEndsRequest(t *testing.T) {
	f := newFixture(t, `
---@stage http.request/secrule
function deny(ctx) ctx:respond(403, "no") end
`)

	err := wrapHooks("secrule", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.False(t, f.called, "the stage is skipped")
	assert.Equal(t, http.StatusForbidden, f.rec.Code)
	assert.Equal(t, "no", f.rec.Body.String())
}

func TestBeforeSetsHeaderAndContinues(t *testing.T) {
	f := newFixture(t, `
---@stage http.request/router
function tag(ctx) ctx:set_header("X-Edge", "sz") end
`)

	err := wrapHooks("router", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
	assert.Equal(t, "sz", string(f.ctx.Header([]byte("X-Edge"))))
	assert.Equal(t, "sz", econtext.Extra(f.ctx).GetSetHeaders()["X-Edge"])
}

func TestHookOfAnotherStageDoesNotRun(t *testing.T) {
	f := newFixture(t, `
---@stage http.request/secrule
function deny(ctx) ctx:respond(403, "no") end
`)

	err := wrapHooks("router", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
}

func TestOtherNamespaceHasNoHooks(t *testing.T) {
	f := newFixture(t, "")

	err := wrapHooks("secrule", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
}

func TestFailingScriptFailsOpen(t *testing.T) {
	f := newFixture(t, `
---@stage http.request/secrule
function boom(ctx) error("boom") end
`)

	err := wrapHooks("secrule", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
}

// TestFailingScriptOnError the request a script fails on goes on, or is
// answered 503 when the script asks to block: a client that makes it fail,
// by a body too long to match in time, does not turn it off.
//
//nolint:funlen
func TestFailingScriptOnError(t *testing.T) {
	const slow = `ctx:body():find("%s*<script")`

	tests := []struct {
		name       string
		give       string
		wantCalled bool
		wantStatus int
	}{
		{"error, skip", `---@on_error skip
---@stage http.request/secrule
function f(ctx) error("boom") end`, true, http.StatusOK},
		{"error, block", `---@on_error block
---@stage http.request/secrule
function f(ctx) error("boom") end`, false, http.StatusServiceUnavailable},
		{"timeout, skip", `---@stage http.request/secrule
function f(ctx) return ` + slow + ` end`, true, http.StatusOK},
		{"timeout, block", `---@on_error block
---@stage http.request/secrule
function f(ctx) return ` + slow + ` end`, false,
			http.StatusServiceUnavailable},
		{"answered, then failed", `---@stage http.request/secrule
function f(ctx) ctx:respond(403) error("boom") end`, false,
			http.StatusForbidden},
		{"response phase, block", `---@on_error block
---@stage http.response/secrule
function f(ctx) error("boom") end`, true, http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.give)
			f.ctx.Request().Body = io.NopCloser(
				strings.NewReader(strings.Repeat(" ", 1<<20)))

			h := wrapHooks("secrule", f.next)
			require.NoError(t, h.Handle(f.ctx))

			assert.Equal(t, tt.wantCalled, f.called)
			assert.Equal(t, tt.wantStatus, f.rec.Code)
		})
	}
}

func TestAfterRunsAfterStageAndCannotRespond(t *testing.T) {
	f := newFixture(t, `
---@stage http.response/secrule
function late(ctx) ctx:respond(500, "late") end
`)

	err := wrapHooks("secrule", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
	assert.Empty(t, f.rec.Body.String())
}

func TestLogReachesTheEdge(t *testing.T) {
	f := newFixture(t, `
---@stage http.request/router
function f(ctx) log.info("hello", ctx:path()) log:debug("dbg") end
`)

	err := wrapHooks("router", f.next).Handle(f.ctx)

	require.NoError(t, err)
	assert.True(t, f.called)
}
