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
	"testing"

	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// _log the action of a rule that only logs its match.
const _log = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_LOG

func TestApplyActionsTags(t *testing.T) {
	ctx := newTestContext(http.MethodGet, "/", "", nil)

	applyActions(ctx, []*rulepb.SecurityAction{
		newAction(t, _tag, map[string]any{"risk": "high", "bot": true}),
		newAction(t, _tag, map[string]any{"risk": "low", "team": "a"}),
	})

	want := map[string]string{"risk": "high", "bot": "true", "team": "a"}
	assert.Equal(t, want, econtext.Extra(ctx).GetTags())
}

func TestLoggedAction(t *testing.T) {
	block := &rulepb.SecurityAction{Type: _block}
	log := &rulepb.SecurityAction{Type: _log}
	tag := &rulepb.SecurityAction{Type: _tag}

	assert.Equal(t, block, loggedAction(block, []*rulepb.SecurityAction{log}))
	assert.Equal(t, log, loggedAction(nil, []*rulepb.SecurityAction{log, tag}))
	assert.Nil(t, loggedAction(nil, nil))
}

func newAction(
	t *testing.T, typ rulepb.SecurityActionType, params map[string]any,
) *rulepb.SecurityAction {
	t.Helper()

	s, err := structpb.NewStruct(params)
	require.NoError(t, err)

	return &rulepb.SecurityAction{Type: typ, Params: s}
}

func TestSetRuleTags(t *testing.T) {
	ctx := newTestContext(http.MethodGet, "/", "", nil)
	econtext.Extra(ctx).Tags = map[string]string{"risk": "high"}

	setRuleTags(ctx, []string{"risk", "bot", "bot"})
	applyActions(ctx, []*rulepb.SecurityAction{
		newAction(t, _tag, map[string]any{"bot": "yes"}),
	})

	want := map[string]string{"risk": "high", "bot": "yes"}
	assert.Equal(t, want, econtext.Extra(ctx).GetTags(),
		"a set tag keeps its value, SET_TAG sets one")
}
