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

// Package traffic holds the stages of the edge chain that run the
// TrafficControl of a namespace: the waiting room (WaitingRoom) and the
// traffic rules (TrafficRule), its redirects, upstream headers and routes.
package traffic

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/core/szhttp/variable"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/envhandlers"
	"github.com/sentinez/sentinez/internal/sentinezhttp/handlers/actionparam"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/trafficrules"
	"google.golang.org/protobuf/types/known/structpb"
)

// TrafficRuleId is the chain stage name of TrafficRule.
const TrafficRuleId = "trafficrule"

// Action params keys (TrafficAction.params).
const (
	// _paramLocation is the REDIRECT target and the ROUTE_TO location.
	_paramLocation = trafficrules.ParamLocation
	// _paramStatus is the REDIRECT status code, 302 by default.
	_paramStatus = "status"
)

// The traffic actions.
const (
	_modifyHeader = rulepb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER
	_redirect     = rulepb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
	_routeTo      = rulepb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO
)

// _maxActions sizes the stack buffer of the actions a request matches;
// more spill to the heap.
const _maxActions = 8

var (
	_ chains.Plugin                        = (*TrafficRule)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*TrafficRule)(nil)
)

// TrafficRule runs the traffic rules of the namespace of a request.
type TrafficRule struct {
	store *trafficrules.TrafficRules
}

func (*TrafficRule) ID() string { return TrafficRuleId }

func (tr *TrafficRule) Provision(env *envhandlers.Env) error {
	tr.store = env.Store().TrafficRules()
	return nil
}

// Handle runs the active rules of the namespace in priority order (see
// evaluate): the first matched redirect answers the request; else the
// headers and routes of the matched rules apply and the request goes on.
func (tr *TrafficRule) Handle(ctx szhttp.Context, next chains.Handler) error {
	chain := tr.store.LoadContext(ctx)
	if len(chain) == 0 {
		return next.Handle(ctx)
	}

	var buf [_maxActions]*rulepb.TrafficAction
	redirectTo, acts := evaluate(ctx, chain, buf[:0])
	if redirectTo != nil {
		return redirect(ctx, redirectTo)
	}

	applyActions(ctx, acts)

	return next.Handle(ctx)
}

// evaluate runs chain in priority order. It stops at the first matched
// redirect rule and returns its action; else it appends the matched actions
// to acts.
func evaluate(
	ctx szhttp.Context,
	chain []trafficrules.Entry,
	acts []*rulepb.TrafficAction,
) (*rulepb.TrafficAction, []*rulepb.TrafficAction) {
	for _, e := range chain {
		if !e.Eval(ctx, nil) {
			continue
		}

		action := e.Rule.GetAction()
		if action.GetType() == _redirect {
			return action, acts
		}

		acts = append(acts, action)
	}

	return nil, acts
}

// applyActions applies the actions in reverse, so the rule with the higher
// priority has the last word on a header or route.
func applyActions(ctx szhttp.Context, acts []*rulepb.TrafficAction) {
	for _, act := range slices.Backward(acts) {
		switch act.GetType() {
		case _modifyHeader:
			modifyHeaders(ctx, act.GetParams())
		case _routeTo:
			loc := actionparam.String(act.GetParams(), _paramLocation)
			if loc != "" {
				econtext.Extra(ctx).RouteLocation = loc
			}
		}
	}
}

// modifyHeaders sets each param as a request header sent upstream.
func modifyHeaders(ctx szhttp.Context, params *structpb.Struct) {
	for k, v := range params.GetFields() {
		if !variable.IsValidHeaderKey(k) {
			continue
		}

		econtext.SetUpstreamHeader(ctx, k, actionparam.Value(v))
	}
}

// redirect answers with the action's location, checked by
// trafficrules.Build, and status.
func redirect(ctx szhttp.Context, action *rulepb.TrafficAction) error {
	location := actionparam.String(action.GetParams(), _paramLocation)
	ctx.SetResponseHeader(szbytestr.HeaderLocation, []byte(location))

	return szhttp.String(ctx, redirectStatus(action), nil)
}

// redirectStatus returns the status param when it is a redirect status,
// else 302.
func redirectStatus(action *rulepb.TrafficAction) int {
	status, err := strconv.Atoi(
		actionparam.String(action.GetParams(), _paramStatus))
	if err != nil {
		return http.StatusFound
	}

	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return status
	default:
		return http.StatusFound
	}
}
