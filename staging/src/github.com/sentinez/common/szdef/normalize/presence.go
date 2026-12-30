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

package normalize

import (
	"github.com/sentinez/common/szdef/presence"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// migrateKey drops the key of a legacy presence condition.
func migrateKey(cond *secpb.Condition) {
	if presence.IsLegacy(cond) {
		cond.Key = ""
	}
}

// migrateCrsKeys is migrateKey on the expressions of the WAF setting crs,
// which NormalizeEdgeSetting leaves as they are otherwise.
func migrateCrsKeys(crs *secpb.Crs) {
	for _, e := range crs.GetExclusions() {
		migrateKeys(e.GetExpr().GetOrCondition())
	}

	for _, o := range crs.GetOverrides() {
		migrateKeys(o.GetExpr().GetOrCondition())
	}
}

func migrateKeys(groups []*secpb.AndCondition) {
	eachCondition(groups, migrateKey)
}

// eachCondition calls fn on the conditions of groups, in their order.
func eachCondition(groups []*secpb.AndCondition,
	fn func(*secpb.Condition)) {
	for _, g := range groups {
		for _, r := range g.GetRules() {
			if r.GetCondition() != nil {
				fn(r.GetCondition())
			}
		}

		eachCondition(g.GetOrCondition(), fn)
		eachCondition(g.GetAndCondition(), fn)
	}
}
