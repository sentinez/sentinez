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

package scripts

import (
	"testing"

	"github.com/sentinez/defense/szscript"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild(t *testing.T) {
	good := &edgepb.Script{
		Id: "a",
		Source: "---@stage http.request/router\n" +
			"function f(c) end",
	}
	off := &edgepb.Script{Id: "b", Source: "syntax error (", Disabled: true}

	first, err := Build(nil, []*edgepb.Script{good, off})
	require.NoError(t, err)
	require.Len(t, first, 1, "a disabled script is not compiled")

	again, err := Build(first, []*edgepb.Script{good})
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.Same(t, first[0], again[0], "an unchanged script is kept")

	other, err := Build(nil, []*edgepb.Script{good})
	require.NoError(t, err)
	assert.NotSame(t, first[0], other[0], "of another namespace")

	bad := &edgepb.Script{Id: "c", Source: "function ("}
	_, err = Build(first, []*edgepb.Script{bad})
	require.Error(t, err)

	none, err := Build(first, nil)
	require.NoError(t, err)
	assert.Empty(t, none)
}

const (
	_matchSrc = `function match(ctx)
  if ctx:path() == "/admin" then
    return "block"
  end
end`
	_keySrc = `function key(ctx)
  if ctx:path() == "/login" then
    return true
  end
end`
	_luaSrc = `function match(ctx) return ctx:header("X") end`

	_none  = secpb.SecurityActionType_SECURITY_ACTION_TYPE_UNSPECIFIED
	_block = secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK
)

func TestRule(t *testing.T) {
	tests := []struct {
		name       string
		give       *secpb.SecRule
		wantErr    error
		wantAction secpb.SecurityActionType
	}{
		{"match", &secpb.SecRule{Script: _matchSrc}, nil, _block},
		{"no script", &secpb.SecRule{}, nil, _none},
		{"lua", &secpb.SecRule{Script: _luaSrc},
			szscript.ErrNotDeclarative, _none},
		{"expr too", &secpb.SecRule{Script: _matchSrc,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}},
			}}, ErrExprAndScript, _none},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Rule(tt.give)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantAction, got.GetAction().GetType())
			assert.Empty(t, got.GetScript())
		})
	}
}

func TestRuleKeepsSource(t *testing.T) {
	give := &secpb.SecRule{Id: "a", Script: _matchSrc}

	got, err := Rule(give)
	require.NoError(t, err)
	assert.Len(t, got.GetExpr().GetOrCondition(), 1)
	assert.Equal(t, "a", got.GetId())
	assert.Equal(t, _matchSrc, give.GetScript(), "r is not modified")
}

func TestKeyRule(t *testing.T) {
	got, err := KeyRule(&secpb.SecRule{Script: _keySrc})
	require.NoError(t, err)
	assert.Len(t, got.GetExpr().GetOrCondition(), 1)
	assert.Empty(t, got.GetScript())

	_, err = KeyRule(&secpb.SecRule{
		Script: `function key(ctx) return ctx:header("K") end`,
	})
	require.ErrorIs(t, err, szscript.ErrNotDeclarative)
}
