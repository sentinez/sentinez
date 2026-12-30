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

package normalize

import (
	"cmp"
	"strconv"

	szprefix "github.com/sentinez/common/szdef/prefix"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
)

// FillIds gives the resource, the rules, the scripts and the conditions of
// edge the ids they lack, derived from the resource and what they hold: the
// same setting always gets the same ones, where NormalizeEdgeSetting draws
// them at random. Call it before NormalizeEdgeSetting, on a setting to
// store.
func FillIds(edge *edgepb.Setting) {
	res := edge.GetIngress().GetResource()
	if res == nil {
		return
	}

	res.Id = cmp.Or(res.GetId(), ResourceId(ResourceNamespace(res)))
	fillSecurityIds(res.GetId(), edge.GetSecurity())
	fillDeliveryIds(res.GetId(), edge.GetDelivery())

	f := newFiller(res.GetId(), "script")
	for _, sc := range edge.GetScripting().GetScripts() {
		f.keep(sc.GetId())
	}

	for _, sc := range edge.GetScripting().GetScripts() {
		f.fill(&sc.Id, _scriptPrefix, sc.GetName())
	}
}

// _scriptPrefix the scripts have no table, so no prefix of their own.
const _scriptPrefix = szprefix.Prefix("scrpt")

func fillSecurityIds(resourceId string, sec *edgepb.Security) {
	fillRules(resourceId, "secrule", szprefix.SecRule, sec.GetSecrules(),
		func(r *secpb.SecRule) *string { return &r.Id })
	fillRules(resourceId, "limiter", szprefix.SecRateLimit,
		sec.GetLimiters(),
		func(r *secpb.RateLimit) *string { return &r.Id })
}

func fillDeliveryIds(resourceId string, dlv *edgepb.Delivery) {
	fillRules(resourceId, "trafficrule", szprefix.TrafficRule,
		dlv.GetTrafficRules(),
		func(r *deliveryrulepb.TrafficRule) *string { return &r.Id })
	fillRules(resourceId, "waitingroom", szprefix.WaitingRoomRule,
		dlv.GetWaitingRooms(),
		func(r *deliveryrulepb.WaitingRoomRule) *string { return &r.Id })
	fillRules(resourceId, "cdn", szprefix.CDNRule, CDNRules(dlv),
		func(r *deliveryrulepb.CDNRule) *string { return &r.Id })
}

// CDNRules the CDN rules dlv holds.
func CDNRules(dlv *edgepb.Delivery) []*deliveryrulepb.CDNRule {
	var rules []*deliveryrulepb.CDNRule
	for _, cdn := range dlv.GetCdn() {
		if cdn.GetRule() != nil {
			rules = append(rules, cdn.GetRule())
		}
	}

	return rules
}

// exprRule a rule of a setting, whatever its kind.
type exprRule interface {
	comparable
	GetId() string
	GetName() string
	GetExpr() *secpb.Expression
}

// fillRules fills the ids of rules, of kind, then of their conditions; id
// points to the one of a rule.
func fillRules[R exprRule](resourceId, kind string, prefix szprefix.Prefix,
	rules []R, id func(R) *string) {
	var none R

	f := newFiller(resourceId, kind)
	for _, r := range rules {
		f.keep(r.GetId())
	}

	for _, r := range rules {
		if r == none {
			continue
		}

		f.fill(id(r), prefix, r.GetName())
		fillConditions(r.GetId(), r.GetExpr())
	}
}

func fillConditions(ruleId string, expr *secpb.Expression) {
	var conds []*secpb.Condition
	f := newFiller(ruleId, "condition")
	eachCondition(expr.GetOrCondition(), func(c *secpb.Condition) {
		conds = append(conds, c)
		f.keep(c.GetId())
	})

	for _, c := range conds {
		// never fails: a condition holds nothing invalid once decoded
		content, _ := proto.MarshalOptions{Deterministic: true}.Marshal(c)
		f.fill(&c.Id, szprefix.Condition, string(content))
	}
}

// filler derives ids that differ from each other and from those kept.
type filler struct {
	scope string
	used  map[string]struct{}
}

func newFiller(owner, kind string) *filler {
	return &filler{
		scope: owner + "/" + kind + "/",
		used:  make(map[string]struct{}),
	}
}

func (f *filler) keep(id string) {
	f.used[id] = struct{}{}
}

// fill sets id, when empty, to the one of prefix derived from name, and
// from the number of those of the same name before it.
func (f *filler) fill(id *string, prefix szprefix.Prefix, name string) {
	for n := 0; *id == ""; n++ {
		next := hashedId(prefix, f.scope+strconv.Itoa(n)+"/"+name)
		if _, taken := f.used[next]; !taken {
			*id = next
			f.keep(next)
		}
	}
}
