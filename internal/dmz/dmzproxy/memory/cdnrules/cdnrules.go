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

// Package cdnrules builds the CDN rules of a namespace
// (types.delivery.v1.CDNRule): the requests whose responses it caches, in
// priority order.
package cdnrules

import (
	"github.com/sentinez/common/szcodec/json"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/defense/szrule"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rulechain"
)

// Entry a rule ready to be evaluated.
type Entry struct {
	Eval szrule.EvalFunc
	Rule *deliveryrulepb.CDNRule
}

// Build the rule chain of the rules of cdns (rulechain.Build).
func Build(cdns []*deliveryrulepb.CDN) ([]Entry, error) {
	rules := make([]*deliveryrulepb.CDNRule, 0, len(cdns))
	for _, cdn := range cdns {
		rules = append(rules, cdn.GetRule())
	}

	return rulechain.Build(rules, newEntry)
}

func newEntry(r *deliveryrulepb.CDNRule) (Entry, error) {
	val, _ := json.Marshal(r)
	szlog.Debugf("cdn rule: load config: %s", val)

	return Entry{Eval: szrule.NewEval(r.GetId(), r.GetExpr()), Rule: r}, nil
}
