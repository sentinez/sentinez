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

// Package rulechain builds the rule chains of a namespace: the rules of a
// kind (secrules, trafficrules...), ready to be evaluated, in priority
// order.
package rulechain

import (
	"cmp"
	"slices"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Rule what a chain reads of a rule.
type Rule interface {
	GetStatus() typepb.Status
	GetPriority() int32
}

// Active the rules of rules a namespace runs, as the others are not built.
func Active[R Rule](rules []R) []R {
	active := make([]R, 0, len(rules))

	for _, r := range rules {
		if r.GetStatus() == typepb.Status_STATUS_ACTIVE {
			active = append(active, r)
		}
	}

	return active
}

// Build the chain of the entries of rules. Inactive rules are skipped and
// the rest are ordered by priority: a higher priority value runs first,
// ties keep their given order. A rule entry rejects fails it.
func Build[R Rule, E any](
	rules []R, entry func(R) (E, error),
) ([]E, error) {
	active := Active(rules)

	slices.SortStableFunc(active, func(a, b R) int {
		return cmp.Compare(b.GetPriority(), a.GetPriority())
	})

	chain := make([]E, 0, len(active))

	for _, r := range active {
		e, err := entry(r)
		if err != nil {
			return nil, err
		}

		chain = append(chain, e)
	}

	return chain, nil
}
