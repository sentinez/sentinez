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
	"slices"

	"github.com/sentinez/core/szhttp"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/handlers/actionparam"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrules"
	"google.golang.org/protobuf/types/known/structpb"
)

// The security actions the handlers tell apart.
const (
	_block     = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK
	_challenge = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_CHALLENGE
	_tag       = rulepb.SecurityActionType_SECURITY_ACTION_TYPE_SET_TAG
)

// _maxActions sizes the stack buffer of the non-terminal actions a request
// matches; more spill to the heap.
const _maxActions = 8

// evaluate runs chain in priority order. It returns the terminal action
// that ends the request, block before challenge with ties to the earlier
// rule, and appends the other matched actions to acts. A block stops the
// scan; a challenge does not, so a later block still applies to a client
// holding a pass.
func evaluate(
	ctx szhttp.Context,
	chain []secrules.Entry,
	mr *rulepb.MatchedRules,
	acts []*rulepb.SecurityAction,
) (*rulepb.SecurityAction, []*rulepb.SecurityAction) {
	var terminal *rulepb.SecurityAction

	for _, e := range chain {
		if !e.Eval(ctx, mr) {
			continue
		}

		action := e.Rule.GetAction()
		switch action.GetType() {
		case _block:
			return action, acts
		case _challenge:
			if terminal == nil {
				terminal = action
			}
		default:
			acts = append(acts, action)
		}
	}

	return terminal, acts
}

// applyActions applies the non-terminal actions in reverse, so the rule
// with the higher priority has the last word on a tag. LOG needs nothing
// beyond the matched event.
func applyActions(ctx szhttp.Context, acts []*rulepb.SecurityAction) {
	for _, act := range slices.Backward(acts) {
		if act.GetType() == _tag {
			setTags(ctx, act.GetParams())
		}
	}
}

// loggedAction is the action a match is logged with: the terminal one, else
// the highest priority one.
func loggedAction(
	terminal *rulepb.SecurityAction, acts []*rulepb.SecurityAction,
) *rulepb.SecurityAction {
	if terminal != nil || len(acts) == 0 {
		return terminal
	}

	return acts[0]
}

// setTags records each param as a request tag.
func setTags(ctx szhttp.Context, params *structpb.Struct) {
	fields := params.GetFields()
	if len(fields) == 0 {
		return
	}

	tags := tagsOf(ctx, len(fields))
	for k, v := range fields {
		tags[k] = actionparam.Value(v)
	}
}

// tagsOf the request tags of ctx, made for n of them when none is set.
func tagsOf(ctx szhttp.Context, n int) map[string]string {
	x := econtext.Extra(ctx)
	if x.Tags == nil {
		x.Tags = make(map[string]string, n)
	}

	return x.Tags
}

// setRuleTags records the tags of the matched conditions as request tags
// with an empty value, keeping the value of a tag already set; a SET_TAG
// action, applied after, sets its own.
func setRuleTags(ctx szhttp.Context, tags []string) {
	if len(tags) == 0 {
		return
	}

	set := tagsOf(ctx, len(tags))
	for _, tag := range tags {
		if _, ok := set[tag]; !ok {
			set[tag] = ""
		}
	}
}
