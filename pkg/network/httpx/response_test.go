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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newHeldContext a context whose response is held, decision deciding it;
// the client is rec.
func newHeldContext(
	t *testing.T, decision szhttp.Hold,
) (*Context, *httptest.ResponseRecorder) {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, rec, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	ctx.SetResponseHeader([]byte("X-Edge"), []byte("1"))
	ctx.HoldResponse(func(int) szhttp.Hold { return decision })

	return ctx, rec
}

// upstreamWrite writes a response as the reverse proxy does: headers,
// status, body.
func upstreamWrite(ctx *Context, status int, body string) {
	w := ctx.Response()
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("X-Upstream", "1")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func TestHoldBodyRelease(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldBody)

	upstreamWrite(ctx, http.StatusCreated, "secret")

	assert.False(t, rec.Flushed)
	assert.Empty(t, rec.Body.String(), "nothing sent while held")
	assert.Equal(t, "secret", string(ctx.ResponseBody()))
	assert.Equal(t, http.StatusCreated, ctx.StatusCode())

	require.NoError(t, ctx.ReleaseResponse())

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "secret", rec.Body.String())
	assert.Equal(t, "text/plain", rec.Header().Get("Content-Type"))
	assert.Equal(t, "1", rec.Header().Get("X-Edge"), "set before the hold")
}

func TestHoldBodyDrop(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldBody)

	upstreamWrite(ctx, http.StatusOK, "secret")
	require.True(t, ctx.DropResponse())
	err := szhttp.String(ctx, http.StatusForbidden, []byte("denied"))
	require.NoError(t, err)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "denied", rec.Body.String())
	assert.Empty(t, rec.Header().Get("X-Upstream"),
		"the headers of the dropped response are not sent")
	assert.Equal(t, http.StatusForbidden, ctx.StatusCode())
}

func TestHoldDrop(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldDrop)

	upstreamWrite(ctx, http.StatusOK, "secret")

	assert.Empty(t, rec.Body.String())
	assert.Nil(t, ctx.ResponseBody())
	require.True(t, ctx.DropResponse())
}

func TestHoldRelease(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldRelease)

	upstreamWrite(ctx, http.StatusNotFound, "streamed")

	assert.Equal(t, http.StatusNotFound, rec.Code, "the status of upstream")

	// sent as written: too late to drop
	assert.Equal(t, "streamed", rec.Body.String())
	assert.False(t, ctx.DropResponse())
	require.NoError(t, ctx.ReleaseResponse())
	assert.Equal(t, "streamed", rec.Body.String(), "not sent twice")
}

// TestHoldBodyOutgrown a body larger than what is held is sent whole,
// and can no longer be dropped.
func TestHoldBodyOutgrown(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldBody)
	first := strings.Repeat("a", _maxCapturedBody)

	upstreamWrite(ctx, http.StatusOK, first)
	assert.Empty(t, rec.Body.String())

	_, err := ctx.Response().Write([]byte("b"))
	require.NoError(t, err)

	assert.Equal(t, first+"b", rec.Body.String())
	assert.Nil(t, ctx.ResponseBody())
	assert.False(t, ctx.DropResponse())
}

// TestHoldImplicitStatus a body written without a status is a 200.
func TestHoldImplicitStatus(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldBody)

	_, _ = ctx.Response().Write([]byte("ok"))
	require.NoError(t, ctx.ReleaseResponse())

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

// TestHoldNothingWritten releases the headers only: the server sends them
// with its implicit 200, or a stage writes a status after.
func TestHoldNothingWritten(t *testing.T) {
	ctx, rec := newHeldContext(t, szhttp.HoldBody)

	require.NoError(t, ctx.ReleaseResponse())
	err := szhttp.String(ctx, http.StatusBadGateway, []byte("down"))
	require.NoError(t, err)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Equal(t, "1", rec.Header().Get("X-Edge"))
}

func TestHoldSwitchingProtocols(t *testing.T) {
	called := false
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, rec, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	ctx.HoldResponse(func(int) szhttp.Hold {
		called = true
		return szhttp.HoldDrop
	})
	ctx.Response().WriteHeader(http.StatusSwitchingProtocols)

	// the recorder drops a 1xx: the status the context recorded tells
	assert.False(t, called, "an upgrade is never held")
	assert.Equal(t, http.StatusSwitchingProtocols, ctx.StatusCode())
	assert.False(t, ctx.DropResponse(), "sent")
}

// TestHoldAfterSent holding a response part of which was sent does
// nothing.
func TestHoldAfterSent(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, rec, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	ctx.SetStatusCode(http.StatusOK)
	ctx.HoldResponse(func(int) szhttp.Hold { return szhttp.HoldDrop })
	ctx.SetBody([]byte("ok"))

	assert.Equal(t, "ok", rec.Body.String())
}

// TestHoldReset the pooled context of the next request holds nothing.
func TestHoldReset(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/", nil)
	ctx := NewContext(req, httptest.NewRecorder(), szhttp.TrustedProxies{})
	ctx.HoldResponse(func(int) szhttp.Hold { return szhttp.HoldDrop })
	require.NoError(t, ctx.Close())

	rec := httptest.NewRecorder()
	next := NewContext(req, rec, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = next.Close() })
	next.SetBody([]byte("ok"))

	assert.Equal(t, "ok", rec.Body.String())
}

// onHeaderTest a write of the response, and the statuses the functions
// of OnResponseHeader are called with.
type onHeaderTest struct {
	name      string
	giveWrite func(w http.ResponseWriter)
	want      []int
}

func onHeaderTests() []onHeaderTest {
	return []onHeaderTest{
		{"status", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusNotFound)
		}, []int{http.StatusNotFound}},
		{"implicit status", func(w http.ResponseWriter) {
			_, _ = w.Write([]byte("x"))
		}, []int{http.StatusOK}},
		{"after early hints", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusCreated)
		}, []int{http.StatusCreated}},
		{"once", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusOK)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte("x"))
		}, []int{http.StatusOK}},
		{"nothing written", func(http.ResponseWriter) {}, nil},
	}
}

func TestOnResponseHeader(t *testing.T) {
	for _, tt := range onHeaderTests() {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestContext(t, "http://example.com/x")
			var got []int
			ctx.OnResponseHeader(func(code int) { got = append(got, code) })

			tt.giveWrite(ctx.Response())

			assert.Equal(t, tt.want, got, "once, with the final status")
		})
	}
}

func TestOnResponseHeaderSetsHeaderBeforeSent(t *testing.T) {
	ctx, rec := newTestContext(t, "http://example.com/x")
	ctx.OnResponseHeader(func(int) {
		ctx.SetResponseHeader([]byte("X-Hook"), []byte("1"))
	})

	ctx.Response().WriteHeader(http.StatusOK)

	assert.Equal(t, "1", rec.Result().Header.Get("X-Hook"))
}

func TestOnResponseHeaderAfterSent(t *testing.T) {
	ctx, _ := newTestContext(t, "http://example.com/x")
	ctx.Response().WriteHeader(http.StatusOK)
	called := false

	ctx.OnResponseHeader(func(int) { called = true })
	_, _ = ctx.Response().Write([]byte("x"))

	assert.False(t, called)
}

func TestResponseSizeHeld(t *testing.T) {
	ctx, _ := newHeldContext(t, szhttp.HoldBody)

	upstreamWrite(ctx, http.StatusOK, "secret")
	assert.Zero(t, ctx.ResponseSize(), "nothing sent while held")

	require.NoError(t, ctx.ReleaseResponse())
	assert.Equal(t, int64(len("secret")), ctx.ResponseSize())
}

func TestResponseSizeDropped(t *testing.T) {
	ctx, _ := newHeldContext(t, szhttp.HoldBody)

	upstreamWrite(ctx, http.StatusOK, "secret")
	require.True(t, ctx.DropResponse())
	err := szhttp.String(ctx, http.StatusForbidden, []byte("denied!"))
	require.NoError(t, err)

	assert.Equal(t, int64(len("denied!")), ctx.ResponseSize(),
		"the dropped body is not counted")
}
