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
	"net/netip"

	"github.com/sentinez/core/szhttp"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// What an expression matches, told without a request: kept next to the
// evaluator (buildEval) so that the two agree.

// MatchesAll reports whether expr matches every request: it has no group
// (execOrCond), or one of its groups is nothing but path prefix "/"
// rules, none included.
func MatchesAll(expr *rulepb.Expression) bool {
	groups := expr.GetOrCondition()
	if len(groups) == 0 {
		return true
	}

	for _, g := range groups {
		if len(g.GetOrCondition()) == 0 && len(g.GetAndCondition()) == 0 &&
			allRootPrefix(g.GetRules()) {
			return true
		}
	}

	return false
}

// IPPrefixes the client IP ranges expr matches the requests of, if it
// matches by nothing else: it has groups, each one rule, IP EQ or IN of
// addresses or CIDRs (szhttp.ParsePrefix). An address matches as the
// prefix of itself.
func IPPrefixes(expr *rulepb.Expression) ([]netip.Prefix, bool) {
	groups := expr.GetOrCondition()
	if len(groups) == 0 {
		return nil, false
	}

	var prefixes []netip.Prefix
	for _, g := range groups {
		if len(g.GetRules()) != 1 || len(g.GetOrCondition()) != 0 ||
			len(g.GetAndCondition()) != 0 {
			return nil, false
		}

		p, ok := condPrefixes(g.GetRules()[0].GetCondition())
		if !ok {
			return nil, false
		}

		prefixes = append(prefixes, p...)
	}

	return prefixes, true
}

// allRootPrefix reports whether every rule is path prefix "/".
func allRootPrefix(rules []*rulepb.Rule) bool {
	for _, r := range rules {
		c := r.GetCondition()
		if c.GetSource() != rulepb.FieldSource_FIELD_SOURCE_PATH ||
			c.GetOperator() != rulepb.Operator_OPERATOR_PREFIX ||
			c.GetValue().GetStringValue() != "/" {
			return false
		}
	}

	return true
}

// condPrefixes the prefixes of an IP EQ or IN condition.
func condPrefixes(c *rulepb.Condition) ([]netip.Prefix, bool) {
	if c.GetSource() != rulepb.FieldSource_FIELD_SOURCE_IP {
		return nil, false
	}

	switch c.GetOperator() {
	case rulepb.Operator_OPERATOR_EQ:
		return valuesPrefixes([]*structpb.Value{c.GetValue()})
	case rulepb.Operator_OPERATOR_IN:
		return valuesPrefixes(c.GetValue().GetListValue().GetValues())
	default:
		return nil, false
	}
}

// valuesPrefixes the prefixes of values, false if any is no IP.
func valuesPrefixes(values []*structpb.Value) ([]netip.Prefix, bool) {
	if len(values) == 0 {
		return nil, false
	}

	prefixes := make([]netip.Prefix, 0, len(values))
	for _, v := range values {
		p, err := szhttp.ParsePrefix(v.GetStringValue())
		if err != nil {
			return nil, false
		}

		prefixes = append(prefixes, p)
	}

	return prefixes, true
}
