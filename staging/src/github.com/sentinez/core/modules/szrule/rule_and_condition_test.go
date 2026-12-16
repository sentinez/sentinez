// Copyright 2026 Sentinéz Labs.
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

package szrule

import (
	"strings"
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func strCond(src secpb.FieldSource, op secpb.Operator, v string,
) *secpb.Rule {
	return strRule(src, "", op, structpb.NewStringValue(v))
}

// orOf a group of its rules, one of which matches.
func orOf(rules ...*secpb.Rule) []*secpb.AndCondition {
	ors := make([]*secpb.AndCondition, 0, len(rules))
	for _, r := range rules {
		ors = append(ors, &secpb.AndCondition{Rules: []*secpb.Rule{r}})
	}

	return ors
}

// bothGroups (method one of two) and (path one of two): the second group
// is an and condition of the first.
func bothGroups(method, prefix string) *secpb.Expression {
	return &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		OrCondition: orOf(
			strCond(_srcMethod, _eq, method),
			strCond(_srcMethod, _eq, "TRACE"),
		),
		AndCondition: []*secpb.AndCondition{{
			OrCondition: orOf(
				strCond(_path, secpb.Operator_OPERATOR_PREFIX, prefix),
				strCond(_path, _eq, "/never"),
			),
		}},
	}}}
}

// TestAndConditionEvaluates the request matches when each of the or
// groups does: PUT /api/test.
func TestAndConditionEvaluates(t *testing.T) {
	tests := []struct {
		name   string
		method string
		prefix string
		want   bool
	}{
		{"both", "PUT", "/api", true},
		{"first only", "PUT", "/other", false},
		{"second only", "GET", "/api", false},
		{"none", "GET", "/other", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eval := NewEval("r", bothGroups(tt.method, tt.prefix))
			assert.Equal(t, tt.want, eval(newTestContext(), nil))
		})
	}
}

func TestAndConditionWithRules(t *testing.T) {
	// the rules, the or group and the and group all need to match
	expr := &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		Rules:       []*secpb.Rule{strCond(_path, _eq, "/api/test")},
		OrCondition: orOf(strCond(_srcMethod, _eq, "PUT")),
		AndCondition: []*secpb.AndCondition{
			{Rules: []*secpb.Rule{strCond(_header, _eq, "x")}},
		},
	}}}

	assert.False(t, NewEval("r", expr)(newTestContext(), nil))

	expr.OrCondition[0].AndCondition[0].Rules[0] = strCond(
		_path, secpb.Operator_OPERATOR_CONTAINS, "test")
	assert.True(t, NewEval("r", expr)(newTestContext(), nil))
}

func TestAndConditionString(t *testing.T) {
	want := `ctx:method() == "PUT" or ctx:method() == "TRACE"`
	got := ExprString(bothGroups("PUT", "/api"))

	assert.Equal(t, `(`+want+`) and (ctx:path():sub(1, 4) == "/api" or `+
		`ctx:path() == "/never")`, got)
}

func TestAndConditionText(t *testing.T) {
	invalid := strCond(_path, secpb.Operator_OPERATOR_MATCHES, "(")
	expr := &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		Rules: []*secpb.Rule{invalid},
		AndCondition: []*secpb.AndCondition{
			{OrCondition: orOf(invalid, invalid)},
		},
	}}}

	assert.Equal(t,
		`path matches "(" and (path matches "(" or path matches "(")`,
		exprText(expr))
}

func TestValidateAndCondition(t *testing.T) {
	require.NoError(t, ValidateExpression(bothGroups("PUT", "/api")))

	empty := &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		AndCondition: []*secpb.AndCondition{{}},
	}}}
	err := ValidateExpression(empty)
	require.Error(t, err)
	require.ErrorIs(t, err, ErrInvalidCondition)
	assert.True(t, strings.HasPrefix(err.Error(),
		"orCondition[0].andCondition[0]: "), err.Error())

	bad := bothGroups("PUT", "/api")
	bad.OrCondition[0].AndCondition[0].OrCondition[0].Rules[0].
		Condition.Operator = secpb.Operator_OPERATOR_GT
	err = ValidateExpression(bad)
	require.ErrorIs(t, err, ErrInvalidCondition)
	assert.ErrorContains(t, err, "orCondition[0].andCondition[0]")
}

func TestValidateAndConditionLimits(t *testing.T) {
	rule := strCond(_path, _eq, "/a")

	deep := &secpb.AndCondition{Rules: []*secpb.Rule{rule}}
	for range _maxDepth {
		deep = &secpb.AndCondition{AndCondition: []*secpb.AndCondition{deep}}
	}

	err := ValidateExpression(&secpb.Expression{
		OrCondition: []*secpb.AndCondition{deep},
	})
	require.ErrorIs(t, err, ErrInvalidCondition)
	assert.ErrorContains(t, err, "nested deeper")

	wide := &secpb.AndCondition{}
	for range _maxConditions + 1 {
		wide.AndCondition = append(wide.AndCondition,
			&secpb.AndCondition{Rules: []*secpb.Rule{rule}})
	}

	err = ValidateExpression(&secpb.Expression{
		OrCondition: []*secpb.AndCondition{wide},
	})
	require.ErrorIs(t, err, ErrInvalidCondition)
	assert.ErrorContains(t, err, "conditions, at most")
}

// tagged is the rule r with the tags.
func tagged(r *secpb.Rule, tags ...string) *secpb.Rule {
	r.Tags = tags
	return r
}

func putTagged(tags ...string) *secpb.Rule {
	return tagged(strCond(_srcMethod, _eq, "PUT"), tags...)
}

func getTagged(tags ...string) *secpb.Rule {
	return tagged(strCond(_srcMethod, _eq, "GET"), tags...)
}

func apiTagged(tags ...string) *secpb.Rule {
	return tagged(strCond(_path, secpb.Operator_OPERATOR_PREFIX, "/api"),
		tags...)
}

func groupOf(rules ...*secpb.Rule) *secpb.AndCondition {
	return &secpb.AndCondition{Rules: rules}
}

func orExpr(groups ...*secpb.AndCondition) *secpb.Expression {
	return &secpb.Expression{OrCondition: groups}
}

type evalTagsCase struct {
	name     string
	giveExpr *secpb.Expression
	wantTags []string
}

// evalTagsCases on PUT /api/test.
func evalTagsCases() []evalTagsCase {
	return []evalTagsCase{
		{"and group", orExpr(groupOf(putTagged("m"), apiTagged("p", "q"))),
			[]string{"m", "p", "q"}},
		{"failed group left out", orExpr(
			groupOf(apiTagged("p"), getTagged("g")),
			groupOf(putTagged("m")),
		), []string{"m"}},
		{"nested or", orExpr(&secpb.AndCondition{
			Rules: []*secpb.Rule{apiTagged("p")},
			OrCondition: []*secpb.AndCondition{
				groupOf(getTagged("g")), groupOf(putTagged("m")),
			},
		}), []string{"p", "m"}},
		{"failed and group", orExpr(&secpb.AndCondition{
			Rules:        []*secpb.Rule{apiTagged("p")},
			AndCondition: []*secpb.AndCondition{groupOf(getTagged("g"))},
		}), nil},
		{"no tags", orExpr(groupOf(putTagged())), nil},
	}
}

// TestEvalTags the tags of the conditions a match went through are
// appended, those of the groups that failed are not.
func TestEvalTags(t *testing.T) {
	for _, tt := range evalTagsCases() {
		t.Run(tt.name, func(t *testing.T) {
			mr := &secpb.MatchedRules{Tags: []string{"before"}}

			NewEval("r", tt.giveExpr)(newTestContext(), mr)

			assert.Equal(t, append([]string{"before"}, tt.wantTags...),
				mr.GetTags())
		})
	}
}
