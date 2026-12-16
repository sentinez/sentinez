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

package secure

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/core/modules/szcrypto/pow"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrules"
	"github.com/sentinez/sentinez/pkg/challenge"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_testDifficulty = 2

	_block     = rulepb.ActionType_ACTION_TYPE_BLOCK
	_challenge = rulepb.ActionType_ACTION_TYPE_CHALLENGE
	_log       = rulepb.ActionType_ACTION_TYPE_LOG
	_redirect  = rulepb.ActionType_ACTION_TYPE_REDIRECT
	_tag       = rulepb.ActionType_ACTION_TYPE_SET_TAG

	_modifyHeader = rulepb.ActionType_ACTION_TYPE_MODIFY_HEADER
	_routeTo      = rulepb.ActionType_ACTION_TYPE_ROUTE_TO
	_none         = rulepb.ActionType_ACTION_TYPE_UNSPECIFIED
)

// rule is one chain entry: its action and whether it matches.
type rule struct {
	action rulepb.ActionType
	match  bool
}

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name      string
		giveRules []rule
		want      rulepb.ActionType
		wantActs  []rulepb.ActionType
	}{
		{"no rules", nil, _none, nil},
		{"no match", []rule{{_block, false}}, _none, nil},
		{"non-terminal only", []rule{{_log, true}, {_tag, true}}, _none,
			[]rulepb.ActionType{_log, _tag}},
		{"block stops scan", []rule{{_log, true}, {_block, true}, {_tag, true}},
			_block, []rulepb.ActionType{_log}},
		{"challenge keeps scanning", []rule{{_challenge, true}, {_log, true}},
			_challenge, []rulepb.ActionType{_log}},
		{"block after challenge", []rule{{_challenge, true}, {_block, true}},
			_block, nil},
		{"challenge beats redirect",
			[]rule{{_redirect, true}, {_challenge, true}},
			_challenge, nil},
		{"unmatched block", []rule{{_challenge, true}, {_block, false}},
			_challenge, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newTestContext(http.MethodGet, "/", "", nil)
			mr := &rulepb.MatchedRules{}

			got, acts := evaluate(ctx, chainOf(tt.giveRules), mr, nil)

			assert.Equal(t, tt.want, got.GetType())
			assert.Equal(t, tt.wantActs, typesOf(acts))
		})
	}
}

func TestSecRuleChallengeServesPage(t *testing.T) {
	sr := newTestSecRule()
	rec := httptest.NewRecorder()
	ctx := newTestContext(http.MethodGet, "/", "", rec)

	require.NoError(t, sr.challenge(ctx, failNext(t)))

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	wantAction := `action="` + challenge.ChallengePath + `"`
	assert.Contains(t, rec.Body.String(), wantAction)
}

func TestSecRuleChallengeValidPass(t *testing.T) {
	sr := newTestSecRule()
	ctx := newTestContext(http.MethodGet, "/", "", nil)
	pass := sr.pow.IssuePass(ctx, time.Minute)
	ctx.SetHeader([]byte("Cookie"), []byte(pass.Name+"="+pass.Value))

	called := false
	next := chains.HandlerFunc(func(szhttp.Context) error {
		called = true
		return nil
	})

	require.NoError(t, sr.challenge(ctx, next))
	assert.True(t, called)
}

func TestSecRuleVerifySolved(t *testing.T) {
	sr := newTestSecRule()
	ch := sr.pow.Make(
		newTestContext(http.MethodGet, "/", "", nil), sr.pow.CurrentSlot())
	body := url.Values{
		"challenge": {ch},
		"nonce":     {firstNonce(sr.pow, ch, true)},
		"redirect":  {"/shop?page=2"},
	}.Encode()

	rec := httptest.NewRecorder()
	ctx := newTestContext(http.MethodPost, challenge.ChallengePath, body, rec)

	require.True(t, challenge.IsVerify(ctx))
	require.NoError(t, sr.verify(ctx))

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/shop?page=2", rec.Header().Get("Location"))
	cookie := rec.Header().Get("Set-Cookie")
	assert.True(t, strings.HasPrefix(cookie, "pow-pass="))
	assert.Contains(t, cookie, "HttpOnly")
}

func TestSecRuleVerifyBadNonce(t *testing.T) {
	sr := newTestSecRule()
	body := url.Values{"challenge": {"ab"}, "nonce": {"x"}}.Encode()
	rec := httptest.NewRecorder()
	ctx := newTestContext(http.MethodPost, challenge.ChallengePath, body, rec)

	require.NoError(t, sr.verify(ctx))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

// TestSecRuleVerifyRetry checks that a challenge that cannot be accepted
// sends the client back for a fresh one, without a pass.
func TestSecRuleVerifyRetry(t *testing.T) {
	sr := newTestSecRule()
	req := newTestContext(http.MethodGet, "/", "", nil)
	slot := sr.pow.CurrentSlot()
	current := sr.pow.Make(req, slot)
	expired := sr.pow.Make(req, slot-2)

	tests := []struct {
		name      string
		giveCh    string
		giveNonce string
	}{
		{"unsolved", current, firstNonce(sr.pow, current, false)},
		{"expired", expired, firstNonce(sr.pow, expired, true)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := url.Values{
				"challenge": {tt.giveCh},
				"nonce":     {tt.giveNonce},
				"redirect":  {"/login"},
			}.Encode()
			rec := httptest.NewRecorder()
			ctx := newTestContext(
				http.MethodPost, challenge.ChallengePath, body, rec)

			require.NoError(t, sr.verify(ctx))
			assert.Equal(t, http.StatusSeeOther, rec.Code)
			assert.Equal(t, "/login", rec.Header().Get("Location"))
			assert.Empty(t, rec.Header().Get("Set-Cookie"))
		})
	}
}

func chainOf(rules []rule) []secrules.Entry {
	chain := make([]secrules.Entry, 0, len(rules))
	for _, r := range rules {
		chain = append(chain, secrules.Entry{
			Eval: func(szhttp.Request, *rulepb.MatchedRules) bool {
				return r.match
			},
			Rule: &secrulepb.SecRule{Action: &rulepb.Action{Type: r.action}},
		})
	}

	return chain
}

func typesOf(acts []*rulepb.Action) []rulepb.ActionType {
	var types []rulepb.ActionType
	for _, a := range acts {
		types = append(types, a.GetType())
	}

	return types
}

func newTestSecRule() *SecRule {
	return &SecRule{
		pow: pow.New([]byte("test-secret"), _testDifficulty, time.Minute),
	}
}

// newTestContext builds a request from the same client each time, so a
// challenge made on one context verifies on another. A nil rec discards
// the response.
func newTestContext(
	method, target, body string, rec http.ResponseWriter,
) szhttp.Context {
	if rec == nil {
		rec = httptest.NewRecorder()
	}

	return httpx.NewContext(newTestRequest(method, target, body), rec,
		szhttp.TrustedProxies{})
}

// newTestRequest a request of a browser to target of a.example.com.
func newTestRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, "https://a.example.com"+target,
		strings.NewReader(body))
	req.Header.Set("User-Agent", "Mozilla/5.0")

	return req
}

func failNext(t *testing.T) chains.Handler {
	return chains.HandlerFunc(func(szhttp.Context) error {
		t.Error("next called")
		return nil
	})
}

// firstNonce returns the first nonce whose Check result on ch equals
// want.
func firstNonce(c *pow.Challenge, ch string, want bool) string {
	var nonce uint64
	for c.Check(ch, nonce) != want {
		nonce++
	}

	return strconv.FormatUint(nonce, 10)
}

// TestEvaluateTags keeps the tags of the matched conditions of the SET_TAG
// rules only.
func TestEvaluateTags(t *testing.T) {
	ctx := newTestContext(http.MethodGet, "/", "", nil)
	mr := &rulepb.MatchedRules{}
	chain, err := secrules.Build([]*secrulepb.SecRule{
		taggedRule(_tag, "set"), taggedRule(_log, "log"),
		taggedRule(_challenge, "challenge"),
	})
	require.NoError(t, err)

	evaluate(ctx, chain, mr, nil)

	assert.Equal(t, []string{"set"}, mr.GetTags())
}

// taggedRule is an active rule of action matching GET, its condition tagged.
func taggedRule(
	action rulepb.ActionType, tag string,
) *secrulepb.SecRule {
	method := &rulepb.Rule{
		Condition: &rulepb.Condition{
			Source:   rulepb.FieldSource_FIELD_SOURCE_METHOD,
			Operator: rulepb.Operator_OPERATOR_EQ,
			Value:    structpb.NewStringValue(http.MethodGet),
		},
		Tags: []string{tag},
	}

	return &secrulepb.SecRule{
		Status: typepb.Status_STATUS_ACTIVE,
		Action: &rulepb.Action{Type: action},
		Expr: &rulepb.Expression{OrCondition: []*rulepb.AndCondition{
			{Rules: []*rulepb.Rule{method}},
		}},
	}
}
