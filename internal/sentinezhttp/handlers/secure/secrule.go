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
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/modules/szcrypto/pow"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/envhandlers"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrules"
	"github.com/sentinez/sentinez/pkg/challenge"
	"github.com/sentinez/sentinez/pkg/pools/matchedrule"
	"github.com/sentinez/sentinez/pkg/pools/secrule"
)

// SecRuleId is the chain stage name of SecRule.
const SecRuleId = "secrule"

var (
	_ chains.Plugin                        = (*SecRule)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*SecRule)(nil)
)

type SecRule struct {
	log   szlog.LogCloser
	store *secrules.SecRule
	pow   *pow.Challenge
}

func (*SecRule) ID() string { return SecRuleId }

func (sr *SecRule) Provision(env *envhandlers.Env) error {
	challenge, err := challenge.New(env.SecretKey())
	if err != nil {
		return fmt.Errorf("new challenge: %w", err)
	}

	sr.pow = challenge
	sr.store = env.Store().SecRule()
	sr.log = env.Logger(typepb.LogType_LOG_TYPE_SECRULE)
	return nil
}

// Handle runs the active rules of the namespace in priority order (see
// evaluate). The tags of the matched conditions are recorded, every matched
// non-terminal action is applied (headers, tags,
// route), then the terminal one decides: block ends the chain, challenge
// serves the proof-of-work page until the client holds a pass, redirect
// sends the client elsewhere. A solved challenge posted to ChallengePath
// is answered here, before any rule.
func (sr *SecRule) Handle(ctx szhttp.Context, next chains.Handler) error {
	if challenge.IsVerify(ctx) {
		return sr.verify(ctx)
	}

	chain := sr.store.LoadContext(ctx)
	if len(chain) == 0 {
		return next.Handle(ctx)
	}

	matched := matchedrule.Acquire()
	defer func() { _ = matched.Close() }()

	var buf [_maxActions]*rulepb.Action
	terminal, acts := evaluate(ctx, chain, matched.MatchedRules, buf[:0])
	if terminal == nil && len(acts) == 0 {
		return next.Handle(ctx)
	}

	setRuleTags(ctx, matched.GetTags())
	applyActions(ctx, acts)
	sr.logMatched(ctx, loggedAction(terminal, acts).GetType(),
		matched.MatchedRules)

	return sr.enforce(ctx, terminal, next)
}

// enforce ends the request as terminal says, or passes it on.
func (sr *SecRule) enforce(
	ctx szhttp.Context, terminal *rulepb.Action, next chains.Handler,
) error {
	switch terminal.GetType() {
	case rulepb.ActionType_ACTION_TYPE_BLOCK:
		return szhttp.Forbidden(ctx)
	case rulepb.ActionType_ACTION_TYPE_CHALLENGE:
		return sr.challenge(ctx, next)
	case rulepb.ActionType_ACTION_TYPE_REDIRECT:
		if done, err := redirect(ctx, terminal); done {
			return err
		}
	}

	return next.Handle(ctx)
}

// logMatched emits a secrule event for the request matched by mr.
func (sr *SecRule) logMatched(
	ctx szhttp.Context, action rulepb.ActionType, mr *rulepb.MatchedRules,
) {
	event := newSecRuleEvent(ctx,
		rulepb.RuleType_RULE_TYPE_SECRULE, action, mr)
	event.Tags = maps.Clone(econtext.Extra(ctx).GetTags())

	// Info releases the event back to the pool.
	sr.log.Info("secrule: matched", event, event)
}

// newSecRuleEvent returns the event of the request ctx, matched by the rules
// of mr of the rule type, with the type of its action; the caller logs it,
// releasing it.
func newSecRuleEvent(
	ctx szhttp.Context,
	ruleType rulepb.RuleType,
	action rulepb.ActionType,
	mr *rulepb.MatchedRules,
) *secrule.SecRuleEvent {
	event := secrule.Acquire()

	event.Action = action
	event.MatchedSecruleIds = append(event.MatchedSecruleIds, mr.GetIds()...)
	event.Messages = append(event.Messages, mr.GetNames()...)
	event.RuleType = ruleType
	event.MatchedTime = ctx.RequestTime().UnixMilli()

	// exported after the request: Keep copies what does not outlive it
	event.RequestId = ctx.RequestId()
	event.RequestDomain = szhttp.Keep(ctx, ctx.Host())
	event.RequestPath = szhttp.Keep(ctx, ctx.URI())
	event.RequestIp = szhttp.Keep(ctx, ctx.RequestIP())
	event.RequestQuery = szhttp.Keep(ctx, ctx.QueryStr())
	event.RequestScheme = ctx.Scheme()
	event.ResourceId = ctx.ResourceId()
	event.TenantId = ctx.TenantId()

	return event
}

// challenge lets a client holding a valid pass through, and serves the
// challenge page to the others.
func (sr *SecRule) challenge(ctx szhttp.Context, next chains.Handler) error {
	if sr.pow.ValidPass(ctx) {
		return next.Handle(ctx)
	}

	ch := sr.pow.Make(ctx, sr.pow.CurrentSlot())

	return szhttp.Challenge(ctx, ch,
		sr.pow.Difficulty(), challenge.ChallengePath)
}

// verify checks the posted nonce, then sets the pass cookie and sends the
// client back to the page it was challenged on. A challenge that expired
// or was made for another client sends it back without a pass, so the
// page serves a fresh one.
func (sr *SecRule) verify(ctx szhttp.Context) error {
	form, err := url.ParseQuery(bytesconv.B2s(ctx.Body()))
	if err != nil {
		return szhttp.BadRequest(ctx)
	}

	nonce, err := strconv.ParseUint(form.Get("nonce"), 10, 64)
	if err != nil {
		return szhttp.BadRequest(ctx)
	}

	location := challenge.LocalPath(form.Get("redirect"))
	ctx.SetResponseHeader(szbytestr.HeaderLocation, []byte(location))

	if !sr.pow.Verify(ctx, form.Get("challenge"), nonce) {
		szlog.Debugf("secrule: challenge rejected: request %s ja4 %s",
			ctx.RequestId(), ctx.JA4())
		return szhttp.String(ctx, http.StatusSeeOther, nil)
	}

	pass := sr.pow.IssuePass(ctx, challenge.PassTTL).String()
	ctx.SetResponseHeader(szbytestr.HeaderSetCookie, []byte(pass))

	return szhttp.String(ctx, http.StatusSeeOther, nil)
}
