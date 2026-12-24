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

package normalize

import (
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
)

// TestNormalizeEdgeSettingPresenceKey the presence conditions keyed by the
// name of their source lose the key, in the rules and in the WAF setting.
//
//nolint:funlen
func TestNormalizeEdgeSettingPresenceKey(t *testing.T) {
	const (
		header = secpb.FieldSource_FIELD_SOURCE_HEADER
		query  = secpb.FieldSource_FIELD_SOURCE_QUERY
		eq     = secpb.Operator_OPERATOR_EQ
	)

	tests := []struct {
		name string
		give *secpb.Condition
		want string
	}{
		{"query eq", &secpb.Condition{Source: query, Key: "query",
			Operator: eq}, ""},
		{"header not in", &secpb.Condition{Source: header, Key: "header",
			Operator: secpb.Operator_OPERATOR_NOT_IN}, ""},
		{"never a presence", &secpb.Condition{Source: query, Key: "query",
			Operator: secpb.Operator_OPERATOR_CONTAINS}, "query"},
		{"parameter header", &secpb.Condition{Source: query, Key: "header",
			Operator: eq}, "header"},
		{"other parameter", &secpb.Condition{Source: query, Key: "q",
			Operator: eq}, "q"},
		{"no key", &secpb.Condition{Source: query, Operator: eq}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule, excl, over := proto.CloneOf(tt.give), proto.CloneOf(tt.give),
				proto.CloneOf(tt.give)

			NormalizeEdgeSetting(&edgepb.Setting{Security: &edgepb.Security{
				Secrules: []*secpb.SecRule{{Expr: nestedExpr(rule)}},
				Ruleset: &secpb.Setting{Crs: &secpb.Crs{
					Exclusions: []*secpb.Exclusion{{Expr: nestedExpr(excl)}},
					Overrides:  []*secpb.RuleOverride{{Expr: nestedExpr(over)}},
				}},
			}})

			assert.Equal(t, tt.want, rule.GetKey())
			assert.Equal(t, tt.want, excl.GetKey())
			assert.Equal(t, tt.want, over.GetKey())
			assert.Empty(t, excl.GetId(), "only the key changes")
		})
	}
}

// nestedExpr cond in a group nested in an or, then in an and group.
func nestedExpr(cond *secpb.Condition) *secpb.Expression {
	leaf := &secpb.AndCondition{Rules: []*secpb.Rule{{Condition: cond}}}

	return &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		AndCondition: []*secpb.AndCondition{{
			OrCondition: []*secpb.AndCondition{leaf},
		}},
	}}}
}
