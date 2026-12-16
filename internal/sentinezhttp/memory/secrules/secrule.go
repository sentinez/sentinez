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

	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/pkg/szjson"
	"github.com/sentinez/pkg/szlog"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rulechain"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/scripts"
)

var _ruleInst = rulechain.New[Entry]()

// New the store of the process.
func New() *SecRule {
	return _ruleInst
}

// Entry is a rule ready to be evaluated: a script rule is converted to its
// expr and action when it loads (scripts.Rule), no Lua runs.
type Entry struct {
	Eval szrule.EvalFunc
	Rule *secrulepb.SecRule
}

// SecRule the rule chain of each namespace.
type SecRule = rulechain.Store[Entry]

// Build the rule chain of rules (rulechain.Build), stored nowhere. A script
// out of the declarative form, or a rule with both an expr and a script,
// fails it.
func Build(rules []*secrulepb.SecRule) ([]Entry, error) {
	return rulechain.Build(rules, newEntry)
}

// newEntry the entry of r, its script converted to its expr and action. The
// tags of the matched conditions are collected for the SET_TAG rules only.
func newEntry(r *secrulepb.SecRule) (Entry, error) {
	val, _ := szjson.Marshal(r)
	szlog.Debugf("rule: load config: %s", val)

	rule, err := scripts.Rule(r)
	if err != nil {
		return Entry{}, fmt.Errorf("secrule %s: %w", r.GetName(), err)
	}

	newEval := szrule.NewUntaggedEval
	if rule.GetAction().GetType() ==
		rulepb.SecurityActionType_SECURITY_ACTION_TYPE_SET_TAG {
		newEval = szrule.NewEval
	}

	return Entry{Eval: newEval(rule.GetId(), rule.GetExpr()), Rule: rule}, nil
}
