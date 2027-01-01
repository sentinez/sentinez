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

package rulescript

import (
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// exprOfRules the expression matching when every one of rules does.
func exprOfRules(rules ...*secpb.Rule) *secpb.Expression {
	return &secpb.Expression{OrCondition: []*secpb.AndCondition{
		{Rules: rules},
	}}
}

// TestPQCPolicies the policies on classical clients an operator writes as
// a script are the expr below, and the script of that expr reads back to
// it.
//
//nolint:funlen
func TestPQCPolicies(t *testing.T) {
	tests := []struct {
		name       string
		give       string
		wantExpr   *secpb.Expression
		wantAction secpb.SecurityActionType
	}{
		{"tag", `function match(ctx)
  if not ctx:tls_pqc() then
    return {type = SZ_SET_TAG, params = {pqc = "no"}}
  end
end`, exprOfRules(cond(_tlsPQC, "", _ne, str("true"))),
			secpb.SecurityActionType_SECURITY_ACTION_TYPE_SET_TAG},
		{"challenge", `function match(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return SZ_CHALLENGE
  end
end`, exprOfRules(
			cond(_path, "", secpb.Operator_OPERATOR_PREFIX, str("/login")),
			cond(_tlsPQC, "", _ne, str("true")),
		), secpb.SecurityActionType_SECURITY_ACTION_TYPE_CHALLENGE},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, action, err := FromScript(tt.give)
			require.NoError(t, err)
			assert.True(t, proto.Equal(tt.wantExpr, expr), "%v", expr)
			assert.Equal(t, tt.wantAction, action.GetType())

			src, err := ToScript(expr, action)
			require.NoError(t, err)

			back, backAction, err := FromScript(src)
			require.NoError(t, err, src)
			assert.True(t, proto.Equal(expr, back), "%s", src)
			assert.True(t, proto.Equal(action, backAction), "%s", src)
		})
	}
}

func TestPQCKeyPolicy(t *testing.T) {
	want := exprOfRules(
		cond(_path, "", secpb.Operator_OPERATOR_PREFIX, str("/login")),
		cond(_tlsPQC, "", _ne, str("true")),
	)

	expr, err := FromKeyScript(`function key(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return true
  end
end`)
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, expr), "%v", expr)

	src, err := ToKeyScript(expr)
	require.NoError(t, err)

	back, err := FromKeyScript(src)
	require.NoError(t, err, src)
	assert.True(t, proto.Equal(expr, back), "%s", src)
}
