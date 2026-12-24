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
	chttp "github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// buildEval returns the evaluation of expr. On a match it appends id, the
// expression and, when tagged, the tags of the conditions the match went
// through to mr.
func buildEval(id string, expr *secpb.Expression, tagged bool) EvalFunc {
	// expr is fixed once built: render it once, not on every match
	name := ExprString(expr)
	expr = normalizeHosts(expr)

	return func(ctx chttp.Request, mr *secpb.MatchedRules) bool {
		var tags *[]string
		if tagged && mr != nil {
			tags = &mr.Tags
		}

		if !execOrCond(ctx, expr.GetOrCondition(), tags) {
			return false
		}

		if mr != nil {
			mr.Ids = append(mr.Ids, id)
			mr.Names = append(mr.Names, name)
		}

		return true
	}
}

// execOrCond reports whether one of orCond matches, an empty one does. The
// tags of the first that matches are appended to tags.
func execOrCond(
	ctx chttp.Request, orCond []*secpb.AndCondition, tags *[]string,
) bool {
	if orCond == nil {
		return true
	}

	for _, andCond := range orCond {
		if matchAnd(ctx, andCond, tags) {
			return true
		}
	}

	return false
}

// matchAnd reports whether andCond matches: its rules, one of its or groups
// and every one of its and groups. Its tags are appended to tags on a
// match, left out otherwise.
func matchAnd(
	ctx chttp.Request, andCond *secpb.AndCondition, tags *[]string,
) bool {
	mark := tagsLen(tags)
	if execAndCond(ctx, andCond, tags) &&
		execOrCond(ctx, andCond.GetOrCondition(), tags) &&
		matchEach(ctx, andCond.GetAndCondition(), tags) {
		return true
	}

	truncateTags(tags, mark)

	return false
}

// matchEach reports whether every one of the groups matches.
func matchEach(
	ctx chttp.Request, groups []*secpb.AndCondition, tags *[]string,
) bool {
	for _, sub := range groups {
		if !matchAnd(ctx, sub, tags) {
			return false
		}
	}

	return true
}

// execAndCond reports whether every rule of andCond matches, appending the
// tags of each to tags; matchAnd drops them when the group fails.
func execAndCond(
	ctx chttp.Request, andCond *secpb.AndCondition, tags *[]string,
) bool {
	if andCond == nil {
		return true
	}

	for _, rule := range andCond.GetRules() {
		if !eval(ctx, rule) {
			return false
		}

		if add := rule.GetTags(); tags != nil && len(add) > 0 {
			*tags = append(*tags, add...)
		}
	}

	return true
}

func tagsLen(tags *[]string) int {
	if tags == nil {
		return 0
	}

	return len(*tags)
}

func truncateTags(tags *[]string, n int) {
	if tags != nil {
		*tags = (*tags)[:n]
	}
}
