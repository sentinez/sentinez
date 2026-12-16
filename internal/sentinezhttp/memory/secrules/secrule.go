// Copyright 2025 Duc-Hung Ho.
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

package secrules

import (
	"fmt"
	"sort"

	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szjson"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szsync"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/scripts"
)

var _ruleInst = &SecRule{
	chains: szsync.NewMap[string, []Entry](),
}

func New() *SecRule {
	return _ruleInst
}

// Entry is a rule ready to be evaluated: a script rule is converted to its
// expr and action when it loads (scripts.Rule), no Lua runs.
type Entry struct {
	Eval szrule.EvalFunc
	Rule *secrulepb.SecRule
}

type SecRule struct {
	chains *szsync.Map[string, []Entry]
}

// Store replaces the rule chain of namespace with Build of rules. A rule
// Build rejects fails the whole call and leaves the previous chain in
// place.
func (sr *SecRule) Store(namespace string, rules []*secrulepb.SecRule) error {
	chain, err := Build(rules)
	if err != nil {
		return err
	}

	sr.Swap(namespace, chain)

	return nil
}

// Build the rule chain of rules, stored nowhere. Inactive rules are
// skipped and the rest are ordered by priority: a higher priority value
// runs first, ties keep their given order. A script out of the
// declarative form, or a rule with both an expr and a script, fails it.
func Build(rules []*secrulepb.SecRule) ([]Entry, error) {
	chain := make([]Entry, 0, len(rules))

	for _, r := range rules {
		if r.GetStatus() != typepb.Status_STATUS_ACTIVE {
			continue
		}

		val, _ := szjson.Marshal(r)
		szlog.Debugf("rule: load config: %s", val)

		e, err := newEntry(r)
		if err != nil {
			return nil, fmt.Errorf("secrule %s: %w", r.GetName(), err)
		}

		chain = append(chain, e)
	}

	sort.SliceStable(chain, func(i, j int) bool {
		return chain[i].Rule.GetPriority() > chain[j].Rule.GetPriority()
	})

	return chain, nil
}

// Swap replaces the rule chain of namespace with chain, built by Build;
// an empty one removes it.
func (sr *SecRule) Swap(namespace string, chain []Entry) {
	if len(chain) == 0 {
		sr.chains.Delete(namespace)
		return
	}

	sr.chains.Store(namespace, chain)
}

// newEntry the entry of r, its script converted to its expr and action. The
// tags of the matched conditions are collected for the SET_TAG rules only.
func newEntry(r *secrulepb.SecRule) (Entry, error) {
	r, err := scripts.Rule(r)
	if err != nil {
		return Entry{}, err
	}

	newEval := szrule.NewUntaggedEval
	if r.GetAction().GetType() == rulepb.ActionType_ACTION_TYPE_SET_TAG {
		newEval = szrule.NewEval
	}

	return Entry{Eval: newEval(r.GetId(), r.GetExpr()), Rule: r}, nil
}

// Load returns the priority-ordered chain of namespace. The result is
// shared and must not be modified.
func (sr *SecRule) Load(namespace string) []Entry {
	chain, _ := sr.chains.Load(namespace)
	return chain
}

func (sr *SecRule) LoadContext(ctx szhttp.Context) []Entry {
	if sr == nil {
		return nil
	}

	return sr.Load(econtext.Extra(ctx).GetNamespace())
}

// Delete removes what namespace holds.
func (sr *SecRule) Delete(namespace string) {
	sr.chains.Delete(namespace)
}
