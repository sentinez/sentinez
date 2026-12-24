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
	"testing"

	"github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrules"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRuleContext the context of a GET of target carrying headers, a name
// and a value by line.
func newRuleContext(
	t *testing.T, target string, headers [][2]string,
) szhttp.Context {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, h := range headers {
		req.Header.Add(h[0], h[1])
	}

	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	return ctx
}

// blocks whether a rule blocking what r matches blocks the request.
func blocks(t *testing.T, ctx szhttp.Context, r *secpb.Rule) bool {
	t.Helper()

	chain, err := secrules.Build([]*secpb.SecRule{{
		Status: typepb.Status_STATUS_ACTIVE,
		Action: &secpb.SecurityAction{Type: _block},
		Expr: &secpb.Expression{OrCondition: []*secpb.AndCondition{
			{Rules: []*secpb.Rule{r}},
		}},
	}})
	require.NoError(t, err)

	got, _ := evaluate(ctx, chain, &secpb.MatchedRules{}, nil)

	return got.GetType() == _block
}

// TestRuleReadsEveryQueryValue a value the upstream reads is one the rules
// read: a repeated parameter, a pair url.ParseQuery rejects.
//
//nolint:funlen
func TestRuleReadsEveryQueryValue(t *testing.T) {
	contains := cond(_query, "cmd", secpb.Operator_OPERATOR_CONTAINS,
		str("evil"))
	ne := cond(_query, "cmd", _opNe,
		str("evil"))
	in := cond(_query, "cmd", _opIn,
		list(t, "bad", "evil"))
	notIn := cond(_query, "cmd", _opNotIn,
		list(t, "bad", "evil"))
	exists := cond(_query, "", _opEq,
		str("cmd"))

	tests := []struct {
		name      string
		giveQuery string
		giveRule  *secpb.Rule
		want      bool
	}{
		{"one", "cmd=evil", contains, true},
		{"none", "a=evil", contains, false},
		{"last", "cmd=ok&cmd=evil", contains, true},
		{"no value matches", "cmd=ok&cmd=fine", contains, false},
		{"semicolon", "cmd=evil;x", contains, true},
		{"bad escape", "cmd=evil%zz", contains, true},
		{"escape before a bad one", "cmd=ev%69l%zz", contains, true},
		{"cut escape", "cmd=evil%6", contains, true},
		{"escaped key", "c%6dd=evil%zz", contains, true},
		{"in, last", "cmd=ok&cmd=evil", in, true},
		{"in, none", "cmd=ok&cmd=fine", in, false},
		{"ne, one equals", "cmd=ok&cmd=evil", ne, false},
		{"ne, none equals", "cmd=ok&cmd=fine", ne, true},
		{"ne, absent", "a=1", ne, true},
		{"not in, one equals", "cmd=ok&cmd=evil", notIn, false},
		{"not in, none equals", "cmd=ok&cmd=fine", notIn, true},
		{"not in, absent", "a=1", notIn, true},
		{"exists, bad escape", "cmd=%zz", exists, true},
		{"exists, semicolon", "cmd=1;2", exists, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newRuleContext(t,
				"http://a.example.com/?"+tt.giveQuery, nil)

			assert.Equal(t, tt.want, blocks(t, ctx, tt.giveRule))
		})
	}
}

// TestRuleReadsEveryHeaderValue as TestRuleReadsEveryQueryValue, for the
// lines of a header sent several times.
func TestRuleReadsEveryHeaderValue(t *testing.T) {
	contains := cond(_header, "X-Cmd", secpb.Operator_OPERATOR_CONTAINS,
		str("evil"))
	ne := cond(_header, "x-cmd", _opNe,
		str("evil"))
	notIn := cond(_header, "X-Cmd", _opNotIn,
		list(t, "bad", "evil"))

	tests := []struct {
		name     string
		give     []string
		giveRule *secpb.Rule
		want     bool
	}{
		{"one", []string{"evil"}, contains, true},
		{"last", []string{"ok", "evil"}, contains, true},
		{"none matches", []string{"ok", "fine"}, contains, false},
		{"absent", nil, contains, false},
		{"ne, one equals", []string{"ok", "evil"}, ne, false},
		{"ne, none equals", []string{"ok", "fine"}, ne, true},
		{"ne, absent", nil, ne, true},
		{"not in, one equals", []string{"ok", "evil"}, notIn, false},
		{"not in, absent", nil, notIn, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var headers [][2]string
			for _, v := range tt.give {
				headers = append(headers, [2]string{"X-Cmd", v})
			}

			ctx := newRuleContext(t, "http://a.example.com/", headers)
			assert.Equal(t, tt.want, blocks(t, ctx, tt.giveRule))
		})
	}
}
