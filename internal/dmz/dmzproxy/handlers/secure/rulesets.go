// Copyright 2025 Duc-Hung Ho.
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

package secure

import (
	"errors"

	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/defense/szcrs"
	"github.com/sentinez/defense/szruleset"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/envhandlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrulesets"
	secrulesetpool "github.com/sentinez/sentinez/pkg/pools/secruleset"
)

// SecRulesetId is the chain stage name of SecRuleset.
const SecRulesetId = "secruleset"

var (
	_ chains.Plugin                        = (*SecRuleset)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*SecRuleset)(nil)
)

type SecRuleset struct {
	log   szlog.LogCloser
	store *secrulesets.Rulesets
}

func (*SecRuleset) ID() string { return SecRulesetId }

func (rs *SecRuleset) Provision(env *envhandlers.Env) error {
	rs.store = env.Store().Rulesets()
	rs.log = env.Logger(typepb.LogType_LOG_TYPE_SECRULESET)
	return nil
}

func (rs *SecRuleset) Handle(ctx szhttp.Context, next chains.Handler) error {
	waf, ok := rs.store.LoadContext(ctx)
	if !ok {
		return next.Handle(ctx)
	}

	return rs.serve(ctx, waf, next)
}

// serve runs the request of ctx through waf: an interrupted request is
// answered the status of the interruption, so is a response the rules
// interrupt, the client never getting it.
func (rs *SecRuleset) serve(
	ctx szhttp.Context, waf coraza.WAF, next chains.Handler,
) error {
	// taken before next: the router rewrites the host and the path
	req := econtext.RuleRequestOf(ctx)
	ruleset := szruleset.NewRulesets(ctx, waf)
	defer func() {
		ruleset.Final(func() { rs.capture(req, ruleset) })
		ruleset.Release()
	}()

	if ruleset.IsRuleEngineOff() {
		return next.Handle(ctx)
	}

	// an error processing the request lets it through, as before the WAF
	// had a say: only an interruption is answered
	if status, ok := interruption(ruleset.ExecIngress()); ok {
		return szhttp.ErrorPage(ctx, status)
	}

	err := next.Handle(ctx)

	if status, ok := interruption(ruleset.ExecEgress()); ok {
		return szhttp.ErrorPage(ctx, status)
	}

	return err
}

// interruption the status to answer when err is an interruption of the
// rules.
func interruption(err error) (int, bool) {
	var interrupted *szruleset.InterruptedError
	if !errors.As(err, &interrupted) {
		return 0, false
	}

	return interrupted.Status, true
}

// capture logs the rules that interrupted req: DENY when the engine
// blocked it, LOG when the engine is DetectionOnly and would have blocked
// it. Only DetectionOnly reports an interruption it did not perform.
func (rs *SecRuleset) capture(
	req econtext.RuleRequest, ruleset *szruleset.Rulesets,
) {
	matched, it, blocked := ruleset.Matched()
	if it == nil {
		return
	}

	event := secrulesetpool.Acquire()
	fillDetections(event, matched)

	event.Behavior = secpb.RuleBehavior_RULE_BEHAVIOR_LOG
	if blocked {
		event.Behavior = secpb.RuleBehavior_RULE_BEHAVIOR_DENY
	}

	inbound, outbound := szcrs.AnomalyScore(ruleset)
	event.TotalScore = int32(inbound + outbound)
	event.RuleType = secpb.RuleType_RULE_TYPE_SECRULESET

	event.MatchedTime = req.MatchedTime
	event.RequestId, event.RequestIp = req.Id, req.Ip
	event.RequestDomain, event.RequestScheme = req.Domain, req.Scheme
	event.RequestPath, event.RequestQuery = req.Path, req.Query
	event.ResourceId, event.TenantId = req.ResourceId, req.TenantId

	rs.log.Info("rulesets: matched", event, event)
}

// fillDetections sets the detecting rules of event: the matched rules with
// a message, but the framework rules. The rule interrupting on the anomaly
// score is one of them; one that denies by itself, as those refusing a body
// that cannot be parsed, is the detection.
func fillDetections(
	event *secrulesetpool.SecRulesetEvent,
	matched []types.MatchedRule,
) {
	for _, rule := range matched {
		id := rule.Rule().ID()
		if szcrs.IsFrameworkRule(id) || rule.Message() == "" {
			continue
		}

		event.MatchedRuleIds = append(event.MatchedRuleIds, int32(id))
		event.Severities = append(
			event.Severities, rule.Rule().Severity().String(),
		)
		// the message of a rule may quote the request
		event.Messages = append(
			event.Messages, econtext.CutValue(rule.Message()))
	}
}
