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

// Package trafficrules holds the traffic rules of the namespaces
// (types.delivery.v1.TrafficRule): the redirects, upstream headers and
// routes of their Delivery, in priority order.
package trafficrules

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sentinez/defense/szrule"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/handlers/actionparam"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rulechain"
)

// ParamLocation is the action param (TrafficAction.params) of the REDIRECT
// target and the ROUTE_TO location.
const ParamLocation = "location"

// errNoAction an active traffic rule without an action type.
var errNoAction = errors.New("no action")

// Entry a rule ready to be evaluated.
type Entry struct {
	Eval szrule.EvalFunc
	Rule *deliveryrulepb.TrafficRule
	// Key tells what the action makes of a request apart from what the
	// others do: a part of the key of the CDN cache.
	Key []byte
}

// Redirects reports whether the rule answers the requests it matches,
// ending the chain.
func (e Entry) Redirects() bool {
	return e.Rule.GetAction().GetType() ==
		secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
}

// TrafficRules the rule chain of each namespace.
type TrafficRules = rulechain.Store[Entry]

// New an empty store.
func New() *TrafficRules {
	return rulechain.New[Entry]()
}

// Build the rule chain of rules (rulechain.Build), stored nowhere. An active
// rule without an action type fails it; a redirect with a missing or unsafe
// location is left out, as it could not answer.
func Build(rules []*deliveryrulepb.TrafficRule) ([]Entry, error) {
	chain, err := rulechain.Build(rules, newEntry)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(chain, unusableRedirect), nil
}

func newEntry(r *deliveryrulepb.TrafficRule) (Entry, error) {
	if r.GetAction().GetType() ==
		secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_UNSPECIFIED {
		return Entry{}, fmt.Errorf("traffic rule %s: %w", r.GetName(),
			errNoAction)
	}

	eval := szrule.NewUntaggedEval(r.GetId(), r.GetExpr())

	return Entry{Eval: eval, Rule: r, Key: actionKey(r.GetAction())}, nil
}

// actionKey the type of action, then its params as they apply, sorted:
// each is preceded by its length, so two actions share no key.
func actionKey(action *secpb.TrafficAction) []byte {
	key := binary.AppendUvarint(nil, uint64(action.GetType()))

	params := action.GetParams()
	for _, name := range slices.Sorted(maps.Keys(params.GetFields())) {
		for _, s := range [...]string{
			name, actionparam.String(params, name),
		} {
			key = binary.AppendUvarint(key, uint64(len(s)))
			key = append(key, s...)
		}
	}

	return key
}

func unusableRedirect(e Entry) bool {
	if !e.Redirects() {
		return false
	}

	location := actionparam.String(
		e.Rule.GetAction().GetParams(), ParamLocation)

	return location == "" || strings.ContainsAny(location, "\r\n")
}
