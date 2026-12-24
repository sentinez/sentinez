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

package szrule

import (
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_path   = secpb.FieldSource_FIELD_SOURCE_PATH
	_header = secpb.FieldSource_FIELD_SOURCE_HEADER
	_ip     = secpb.FieldSource_FIELD_SOURCE_IP
	_eq     = secpb.Operator_OPERATOR_EQ
	_notIn  = secpb.Operator_OPERATOR_NOT_IN
)

func strRule(
	src secpb.FieldSource, key string, op secpb.Operator, v *structpb.Value,
) *secpb.Rule {
	return &secpb.Rule{Condition: &secpb.Condition{
		Source: src, Key: key, Operator: op, Value: v,
	}}
}

func and(
	or []*secpb.AndCondition, rules ...*secpb.Rule,
) *secpb.AndCondition {
	return &secpb.AndCondition{Rules: rules, OrCondition: or}
}

// ofRules the expression matching all of rules.
func ofRules(rules ...*secpb.Rule) *secpb.Expression {
	return &secpb.Expression{
		OrCondition: []*secpb.AndCondition{and(nil, rules...)},
	}
}

func TestExprString(t *testing.T) {
	login := strRule(_path, "", _eq, structpb.NewStringValue("/login"))
	debug := strRule(_header, "X-Debug", _eq, structpb.NewStringValue("1"))
	regex := strRule(_path, "", secpb.Operator_OPERATOR_MATCHES,
		structpb.NewStringValue("^/a"))
	invalid := strRule(_path, "", secpb.Operator_OPERATOR_MATCHES,
		structpb.NewStringValue("("))

	tests := []struct {
		name string
		give *secpb.Expression
		want string
	}{
		{name: "nil", want: "true"},
		{
			name: "lua",
			give: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				and(nil, login, debug), and(nil, login),
			}},
			want: `ctx:path() == "/login" and ctx:header("X-Debug") == "1"` +
				` or ctx:path() == "/login"`,
		},
		{"regex", ofRules(regex), `re.match(ctx:path(), "^/a")`},
		{"not declarative", ofRules(invalid), `path matches "("`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ExprString(tt.give))
		})
	}
}

// nolint:funlen
func TestExprText(t *testing.T) {
	login := strRule(_path, "", _eq, structpb.NewStringValue("/login"))
	apiKey := strRule(
		_header, "x-api-key", _eq, structpb.NewStringValue("k"),
	)
	ips, err := structpb.NewList([]any{"10.0.0.1", "10.0.0.2"})
	require.NoError(t, err)
	notIps := strRule(_ip, "", _notIn, structpb.NewListValue(ips))

	tests := []struct {
		name string
		give *secpb.Expression
		want string
	}{
		{name: "nil", want: "true"},
		{
			name: "empty conjunction",
			give: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{and(nil)},
			},
			want: "true",
		},
		{
			name: "single conjunction",
			give: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				and(nil, login, apiKey),
			}},
			want: `path eq "/login" and header["x-api-key"] eq "k"`,
		},
		{
			name: "disjunction",
			give: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				and(nil, login, apiKey), and(nil, notIps),
			}},
			want: `(path eq "/login" and header["x-api-key"] eq "k")` +
				` or ip not in ["10.0.0.1", "10.0.0.2"]`,
		},
		{
			name: "nested disjunction",
			give: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				and([]*secpb.AndCondition{
					and(nil, apiKey), and(nil, notIps),
				}, login),
			}},
			want: `path eq "/login" and (header["x-api-key"] eq "k"` +
				` or ip not in ["10.0.0.1", "10.0.0.2"])`,
		},
		{
			name: "key named after source",
			give: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				and(nil, strRule(
					_header, "header", _eq, structpb.NewNumberValue(1.5),
				)),
			}},
			want: `header["header"] eq 1.5`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, exprText(tt.give))
		})
	}
}
