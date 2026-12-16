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

package secrules

import (
	"net/netip"
	"testing"

	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_block = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK
	_log   = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_LOG
)

func TestBlockedPrefixes(t *testing.T) {
	path := cond(rulepb.FieldSource_FIELD_SOURCE_PATH,
		rulepb.Operator_OPERATOR_PREFIX, structpb.NewStringValue("/"))

	tests := []struct {
		name string
		give *secrulepb.SecRule
		want []string
	}{
		{name: "block", give: rule(_block, group(ipEq("10.0.0.0/8"))),
			want: []string{"10.0.0.0/8"}},
		{name: "log action", give: rule(_log, group(ipEq("192.0.2.1")))},
		{name: "not by ip alone", give: rule(_block,
			group(ipEq("192.0.2.1"), path))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chain, err := Build([]*secrulepb.SecRule{tt.give})
			require.NoError(t, err)

			assert.Equal(t, prefixes(t, tt.want), BlockedPrefixes(chain))
		})
	}
}

func TestBlockedPrefixesSkipsInactive(t *testing.T) {
	r := rule(_block, group(ipEq("192.0.2.1")))
	r.Status = typepb.Status_STATUS_DISABLE

	chain, err := Build([]*secrulepb.SecRule{r})
	require.NoError(t, err)

	assert.Empty(t, BlockedPrefixes(chain))
}

func TestBlockedPrefixesScript(t *testing.T) {
	chain, err := Build([]*secrulepb.SecRule{{
		Status: typepb.Status_STATUS_ACTIVE,
		Script: `function match(ctx)
  if ctx:ip() == "192.0.2.1" then return SZ_BLOCK end
end`,
	}})
	require.NoError(t, err)

	assert.Equal(t, prefixes(t, []string{"192.0.2.1/32"}),
		BlockedPrefixes(chain))
}

func rule(action rulepb.SecurityActionType, groups ...*rulepb.AndCondition,
) *secrulepb.SecRule {
	return &secrulepb.SecRule{
		Status: typepb.Status_STATUS_ACTIVE,
		Action: &rulepb.SecurityAction{Type: action},
		Expr:   &rulepb.Expression{OrCondition: groups},
	}
}

func group(rules ...*rulepb.Rule) *rulepb.AndCondition {
	return &rulepb.AndCondition{Rules: rules}
}

func cond(source rulepb.FieldSource, op rulepb.Operator,
	value *structpb.Value) *rulepb.Rule {
	return &rulepb.Rule{Condition: &rulepb.Condition{
		Source: source, Operator: op, Value: value,
	}}
}

func ipEq(v string) *rulepb.Rule {
	return cond(rulepb.FieldSource_FIELD_SOURCE_IP,
		rulepb.Operator_OPERATOR_EQ, structpb.NewStringValue(v))
}

func prefixes(t *testing.T, list []string) []netip.Prefix {
	t.Helper()

	var got []netip.Prefix
	for _, s := range list {
		got = append(got, netip.MustParsePrefix(s))
	}

	return got
}
