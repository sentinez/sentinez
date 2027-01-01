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

package secure

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _responseRules deny a request to /admin (phase 1), a response with the
// header X-Leak (phase 3) and a text body with "secret" (phase 4).
const _responseRules = `
SecResponseBodyAccess On
SecResponseBodyMimeType text/plain
SecRule REQUEST_URI "@contains /admin" "id:1,phase:1,deny"
SecRule RESPONSE_HEADERS:X-Leak "@rx ." "id:3,phase:3,deny"
SecRule RESPONSE_BODY "@contains secret" "id:4,phase:4,deny"
`

func newResponseWAF(t *testing.T, engine string) coraza.WAF {
	t.Helper()

	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine " + engine + "\n" + _responseRules,
	))
	require.NoError(t, err)

	return waf
}

// upstreamNext answers as an upstream: the header header (when not ""),
// a text body.
func upstreamNext(header, body string) chains.Handler {
	return chains.HandlerFunc(func(ctx szhttp.Context) error {
		if header != "" {
			ctx.SetResponseHeader([]byte(header), []byte("1"))
		}

		ctx.SetResponseHeader([]byte("Content-Type"), []byte("text/plain"))
		ctx.SetStatusCode(http.StatusCreated)
		ctx.SetBody([]byte(body))

		return nil
	})
}

func newTestRuleset() *SecRuleset {
	return &SecRuleset{log: benchLog(typepb.LogType_LOG_TYPE_SECRULESET)}
}

// TestSecRulesetResponseDenied a response the rules deny never reaches
// the client: it gets the 403 page instead.
func TestSecRulesetResponseDenied(t *testing.T) {
	tests := []struct {
		name       string
		giveHeader string
		giveBody   string
	}{
		{name: "body", giveBody: "the secret is 42"},
		{name: "header", giveHeader: "X-Leak", giveBody: "fine"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := newTestContext(http.MethodGet, "/", "", rec)

			err := newTestRuleset().serve(ctx, newResponseWAF(t, "On"),
				upstreamNext(tt.giveHeader, tt.giveBody))

			require.NoError(t, err)
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.NotContains(t, rec.Body.String(), tt.giveBody)
			assert.Empty(t, rec.Header().Get("X-Leak"))
		})
	}
}

// TestSecRulesetResponsePassed a response the rules let through reaches
// the client whole, once.
func TestSecRulesetResponsePassed(t *testing.T) {
	tests := []struct {
		name       string
		giveEngine string
		giveBody   string
	}{
		{name: "clean", giveEngine: "On", giveBody: "hello"},
		{
			name:       "detection only",
			giveEngine: "DetectionOnly",
			giveBody:   "the secret is 42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := newTestContext(http.MethodGet, "/", "", rec)

			err := newTestRuleset().serve(ctx,
				newResponseWAF(t, tt.giveEngine), upstreamNext("", tt.giveBody))

			require.NoError(t, err)
			assert.Equal(t, http.StatusCreated, rec.Code)
			assert.Equal(t, tt.giveBody, rec.Body.String())
			assert.Equal(t, "text/plain", rec.Header().Get("Content-Type"))
		})
	}
}

// TestSecRulesetRequestDenied a request the rules deny goes no further.
func TestSecRulesetRequestDenied(t *testing.T) {
	rec := httptest.NewRecorder()
	ctx := newTestContext(http.MethodGet, "/admin", "", rec)

	err := newTestRuleset().serve(ctx, newResponseWAF(t, "On"), failNext(t))

	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

// TestSecRulesetServerName SERVER_NAME is the host the edge serves: a rule
// limited to it applies however the client writes the host.
func TestSecRulesetServerName(t *testing.T) {
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine On\n" +
			`SecRule SERVER_NAME "@streq a.example.com" "id:1,phase:1,deny"`,
	))
	require.NoError(t, err)

	for _, give := range []string{
		"a.example.com", "A.example.com", "a.example.com:443",
		"a.example.com.",
	} {
		t.Run(give, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := newTestRequest(http.MethodGet, "/", "")
			req.Host = give
			ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})

			require.NoError(t, newTestRuleset().serve(ctx, waf, failNext(t)))
			assert.Equal(t, http.StatusForbidden, rec.Code)
		})
	}
}

// TestSecRulesetEventKeepsTheRequest the event of a response the rules deny
// has the domain and the path of the client: the router rewrites them
// before the response is inspected.
func TestSecRulesetEventKeepsTheRequest(t *testing.T) {
	var logs bytes.Buffer
	rs := &SecRuleset{log: szlog.NewLogCloser("test",
		typepb.LogType_LOG_TYPE_SECRULESET, szlog.LevelInfo,
		szlog.WithWriter(&logs))}
	ctx := newTestContext(http.MethodGet, "/client", "",
		httptest.NewRecorder())
	ctx.SetHost([]byte("client.example.com"))

	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		ctx.SetHost([]byte("10.0.0.1:8080"))
		ctx.SetPath([]byte("/upstream"))

		return upstreamNext("", "the secret is 42").Handle(ctx)
	})
	require.NoError(t, rs.serve(ctx, newResponseWAF(t, "On"), next))

	assert.Contains(t, logs.String(), `"request_domain":"client.example.com"`)
	// httptest.NewRequest gives an absolute target
	assert.Contains(t, logs.String(),
		`"request_path":"https://client.example.com/client"`)
}
