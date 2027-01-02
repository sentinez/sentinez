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

package space

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// script a secrule blocking the requests cond matches.
func script(cond string) *secpb.SecRule {
	return &secpb.SecRule{Script: `function match(ctx)
  if ` + cond + ` then return "block" end
end`}
}

// keyed a secrule on the query, its condition keyed by "query".
func keyed(op secpb.Operator, value any) *secpb.SecRule {
	v, _ := structpb.NewValue(value)

	return &secpb.SecRule{Expr: exprOf(&secpb.Rule{
		Condition: &secpb.Condition{
			Source: secpb.FieldSource_FIELD_SOURCE_QUERY, Key: "query",
			Operator: op, Value: v,
		},
	})}
}

type keyCase struct {
	name     string
	giveRule *secpb.SecRule
	give     string // query
	want     bool
}

// keyCases on a parameter named query, then on the presence conditions
// written with it as key.
func keyCases() []keyCase {
	const (
		eq       = secpb.Operator_OPERATOR_EQ
		in       = secpb.Operator_OPERATOR_IN
		notIn    = secpb.Operator_OPERATOR_NOT_IN
		contains = secpb.Operator_OPERATOR_CONTAINS
	)

	evil := script(`ctx:query("query") == "evil"`)
	other := script(`ctx:query("query") ~= "good"`)
	names := []any{"a", "b"}

	return []keyCase{
		{"script eq", evil, "query=evil", true},
		{"script eq, other value", evil, "query=good", false},
		{"script eq, parameter evil", evil, "evil=1", false},
		{"script ne", other, "query=evil", true},
		{"script ne, equal", other, "query=good", false},
		{"script find", script(`ctx:query("query"):find("vi", 1, true)`),
			"query=evil", true},
		{"script match", script(`re.match(ctx:query("query"), "^ev")`),
			"query=evil", true},
		{"contains", keyed(contains, "vi"), "query=evil", true},
		{"presence eq", keyed(eq, "a"), "a=1", true},
		{"presence eq, missing", keyed(eq, "a"), "query=a", false},
		{"presence in", keyed(in, names), "a=1&b=2", true},
		{"presence not in", keyed(notIn, names), "query=a", true},
	}
}

// TestLoadConditionKey a rule on the parameter query compares its value,
// and a stored presence condition keeps its meaning.
func TestLoadConditionKey(t *testing.T) {
	const ns = "load-key.example"

	for _, tt := range keyCases() {
		t.Run(tt.name, func(t *testing.T) {
			st := securedSetting(ns, "srule_1", "srlim_1", false)
			rule := st.GetSecurity().GetSecrules()[0]
			rule.Expr, rule.Script = tt.giveRule.Expr, tt.giveRule.Script

			r := newSyncRegistry()
			r.load("", st)
			chain := runs(r, ns).SecRules
			require.Len(t, chain, 1)

			ctx := httpx.NewContext(
				httptest.NewRequest(http.MethodGet, "/?"+tt.give, nil),
				httptest.NewRecorder(), szhttp.TrustedProxies{})

			assert.Equal(t, tt.want, chain[0].Eval(ctx, nil))
		})
	}
}
