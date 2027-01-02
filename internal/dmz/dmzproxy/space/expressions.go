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

package space

import (
	"fmt"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/defense/szrule"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// checkExpressions fails on the first expression of s with a condition the
// schema refuses (szrule.ValidateExpression), whatever the status of its
// rule: it would load and never match.
func checkExpressions(s *edgepb.Setting) error {
	sec, dlv := s.GetSecurity(), s.GetDelivery()
	crs := sec.GetRuleset().GetCrs()

	for _, err := range []error{
		checkRules("secrule", sec.GetSecrules()),
		checkRules("rate limit", sec.GetLimiters()),
		checkRules("ruleset exclusion", crs.GetExclusions()),
		checkRules("ruleset override", crs.GetOverrides()),
		checkRules("cdn rule", normalize.CDNRules(dlv)),
		checkRules("waiting room", dlv.GetWaitingRooms()),
		checkRules("traffic rule", dlv.GetTrafficRules()),
	} {
		if err != nil {
			return err
		}
	}

	return nil
}

// checkRules fails on the first invalid expression of rules, of kind.
func checkRules[R interface{ GetExpr() *secpb.Expression }](kind string,
	rules []R) error {
	for i, r := range rules {
		if err := szrule.ValidateExpression(r.GetExpr()); err != nil {
			return fmt.Errorf("%s %s: %w", kind, ruleName(r, i), err)
		}
	}

	return nil
}

// ruleName the name of r, the rule i of its list, or its position: an
// exclusion has none.
func ruleName(r any, i int) string {
	if n, ok := r.(interface{ GetName() string }); ok && n.GetName() != "" {
		return n.GetName()
	}

	return fmt.Sprintf("#%d", i+1)
}
