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
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// What an expression matches, told without a request: kept next to the
// evaluator (buildEval) so that the two agree.

// MatchesAll reports whether expr matches every request: it has no group
// (execOrCond), or one of its groups is nothing but path prefix "/"
// rules, none included.
func MatchesAll(expr *secpb.Expression) bool {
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
func IPPrefixes(expr *secpb.Expression) ([]netip.Prefix, bool) {
	groups := expr.GetOrCondition()
	if len(groups) == 0 {
		return nil, false
	}

	var prefixes []netip.Prefix
	for _, g := range groups {
		p, ok := condPrefixes(soleCondition(g))
		if !ok {
			return nil, false
		}

		prefixes = append(prefixes, p...)
	}

	return prefixes, true
}

// MatchesClassical reports whether expr matches every request of a client
// whose key exchange is not post-quantum: one of its groups is that
// condition (FIELD_SOURCE_TLS_PQC) and nothing else.
func MatchesClassical(expr *secpb.Expression) bool {
	for _, g := range expr.GetOrCondition() {
		if condClassical(soleCondition(g)) {
			return true
		}
	}

	return false
}

// soleCondition the condition g is, nil if it holds anything else.
func soleCondition(g *secpb.AndCondition) *secpb.Condition {
	if len(g.GetRules()) != 1 || len(g.GetOrCondition()) != 0 ||
		len(g.GetAndCondition()) != 0 {
		return nil
	}

	return g.GetRules()[0].GetCondition()
}

// allRootPrefix reports whether every rule is path prefix "/".
func allRootPrefix(rules []*secpb.Rule) bool {
	for _, r := range rules {
		c := r.GetCondition()
		if c.GetSource() != secpb.FieldSource_FIELD_SOURCE_PATH ||
			c.GetOperator() != secpb.Operator_OPERATOR_PREFIX ||
			c.GetValue().GetStringValue() != "/" {
			return false
		}
	}

	return true
}

// condClassical reports whether c is "not post-quantum", in either form.
func condClassical(c *secpb.Condition) bool {
	return c.GetSource() == secpb.FieldSource_FIELD_SOURCE_TLS_PQC &&
		matchBool(false, c) && !matchBool(true, c)
}

// condPrefixes the prefixes of an IP EQ or IN condition.
func condPrefixes(c *secpb.Condition) ([]netip.Prefix, bool) {
	if c.GetSource() != secpb.FieldSource_FIELD_SOURCE_IP {
		return nil, false
	}

	switch c.GetOperator() {
	case secpb.Operator_OPERATOR_EQ:
		return valuesPrefixes([]*structpb.Value{c.GetValue()})
	case secpb.Operator_OPERATOR_IN:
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
