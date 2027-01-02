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

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_block = secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK
	_log   = secpb.SecurityActionType_SECURITY_ACTION_TYPE_LOG
)

func TestBlockedPrefixes(t *testing.T) {
	path := cond(secpb.FieldSource_FIELD_SOURCE_PATH,
		secpb.Operator_OPERATOR_PREFIX, structpb.NewStringValue("/"))

	tests := []struct {
		name string
		give *secpb.SecRule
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
			chain, err := Build([]*secpb.SecRule{tt.give})
			require.NoError(t, err)

			assert.Equal(t, prefixes(t, tt.want), BlockedPrefixes(chain))
		})
	}
}

func TestBlockedPrefixesSkipsInactive(t *testing.T) {
	r := rule(_block, group(ipEq("192.0.2.1")))
	r.Status = typepb.Status_STATUS_DISABLE

	chain, err := Build([]*secpb.SecRule{r})
	require.NoError(t, err)

	assert.Empty(t, BlockedPrefixes(chain))
}

func TestBlockedPrefixesScript(t *testing.T) {
	chain, err := Build([]*secpb.SecRule{{
		Status: typepb.Status_STATUS_ACTIVE,
		Script: `function match(ctx)
  if ctx:ip() == "192.0.2.1" then return SZ_BLOCK end
end`,
	}})
	require.NoError(t, err)

	assert.Equal(t, prefixes(t, []string{"192.0.2.1/32"}),
		BlockedPrefixes(chain))
}

//nolint:funlen
func TestBlocksClassical(t *testing.T) {
	classical := cond(secpb.FieldSource_FIELD_SOURCE_TLS_PQC,
		secpb.Operator_OPERATOR_EQ, structpb.NewStringValue("false"))
	disabled := rule(_block, group(classical))
	disabled.Status = typepb.Status_STATUS_DISABLE

	script := func(body string) *secpb.SecRule {
		return &secpb.SecRule{Status: typepb.Status_STATUS_ACTIVE,
			Script: "function match(ctx)\n" + body + "\nend"}
	}

	tests := []struct {
		name string
		give *secpb.SecRule
		want bool
	}{
		{name: "block", give: rule(_block, group(classical)), want: true},
		{name: "one group suffices", want: true,
			give: rule(_block, group(ipEq("192.0.2.1")), group(classical))},
		{name: "script", want: true, give: script(
			"if not ctx:tls_pqc() then return SZ_BLOCK end")},
		{name: "script or", want: true, give: script(
			`if ctx:path() == "/a" or not ctx:tls_pqc() then
  return SZ_BLOCK
end`)},
		{name: "script and", give: script(
			`if ctx:path() == "/a" and not ctx:tls_pqc() then
  return SZ_BLOCK
end`)},
		{name: "script challenge", give: script(
			"if not ctx:tls_pqc() then return SZ_CHALLENGE end")},
		{name: "log action", give: rule(_log, group(classical))},
		{name: "one more condition",
			give: rule(_block, group(classical, ipEq("192.0.2.1")))},
		{name: "inactive", give: disabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chain, err := Build([]*secpb.SecRule{tt.give})
			require.NoError(t, err)

			assert.Equal(t, tt.want, BlocksClassical(chain))
		})
	}
}

func rule(action secpb.SecurityActionType, groups ...*secpb.AndCondition,
) *secpb.SecRule {
	return &secpb.SecRule{
		Status: typepb.Status_STATUS_ACTIVE,
		Action: &secpb.SecurityAction{Type: action},
		Expr:   &secpb.Expression{OrCondition: groups},
	}
}

func group(rules ...*secpb.Rule) *secpb.AndCondition {
	return &secpb.AndCondition{Rules: rules}
}

func cond(source secpb.FieldSource, op secpb.Operator,
	value *structpb.Value) *secpb.Rule {
	return &secpb.Rule{Condition: &secpb.Condition{
		Source: source, Operator: op, Value: value,
	}}
}

func ipEq(v string) *secpb.Rule {
	return cond(secpb.FieldSource_FIELD_SOURCE_IP,
		secpb.Operator_OPERATOR_EQ, structpb.NewStringValue(v))
}

func prefixes(t *testing.T, list []string) []netip.Prefix {
	t.Helper()

	var got []netip.Prefix
	for _, s := range list {
		got = append(got, netip.MustParsePrefix(s))
	}

	return got
}
