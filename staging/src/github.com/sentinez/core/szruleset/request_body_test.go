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

package szruleset

import (
	"net/http"
	"testing"

	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// httpContext szhttp.Context, under a name that does not clash with its
// Context method once embedded.
type httpContext = szhttp.Context

// bodyContext a context of which the WAF calls Body only: the request
// body stream is never read, so it stays whole for the upstream (any
// other call panics).
type bodyContext struct {
	httpContext
	body []byte
}

func (c *bodyContext) Body() []byte { return c.body }

// bodyTransaction a transaction of a WAF reading request bodies up to 16
// bytes, limitAction past it, whose rule 1 denies a body with "attack".
func bodyTransaction(t *testing.T, limitAction string) types.Transaction {
	t.Helper()

	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine On\n" +
			"SecRequestBodyAccess On\n" +
			"SecRequestBodyLimit 16\n" +
			"SecRequestBodyLimitAction " + limitAction + "\n" +
			`SecRule REQUEST_BODY "@contains attack" "id:1,phase:2,deny"`,
	))
	require.NoError(t, err)

	tx := waf.NewTransaction()
	t.Cleanup(func() { assert.NoError(t, tx.Close()) })

	tx.ProcessURI("/x", http.MethodPost, "HTTP/1.1")
	tx.AddRequestHeader("Content-Type", "application/x-www-form-urlencoded")
	tx.ProcessRequestHeaders()

	return tx
}

func TestProcessRequestBodyInterrupted(t *testing.T) {
	tests := []struct {
		name       string
		giveBody   string
		wantRuleId int
		wantStatus int
	}{
		{
			name:       "inspected",
			giveBody:   "a=attack",
			wantRuleId: 1,
			wantStatus: http.StatusForbidden,
		},
		{
			// Body read the first 16 bytes of a longer body: the WAF
			// still sees it reach its limit
			name:       "over the limit",
			giveBody:   "0123456789abcdef",
			wantStatus: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := bodyTransaction(t, "Reject")
			ctx := &bodyContext{body: []byte(tt.giveBody)}

			it, err := processRequestBody(ctx, tx)

			require.NoError(t, err)
			require.NotNil(t, it)
			assert.Equal(t, tt.wantRuleId, it.RuleID)
			assert.Equal(t, tt.wantStatus, it.Status)
		})
	}
}

func TestProcessRequestBodyPassed(t *testing.T) {
	tests := []struct {
		name            string
		giveBody        string
		giveLimitAction string
	}{
		{name: "clean", giveBody: "hello", giveLimitAction: "Reject"},
		{
			name:            "over the limit, partial",
			giveBody:        "0123456789abcdef",
			giveLimitAction: "ProcessPartial",
		},
		{name: "empty", giveLimitAction: "Reject"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := bodyTransaction(t, tt.giveLimitAction)
			ctx := &bodyContext{body: []byte(tt.giveBody)}

			it, err := processRequestBody(ctx, tx)

			require.NoError(t, err)
			assert.Nil(t, it)
		})
	}
}
