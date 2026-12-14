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

package szcrs

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	crslang "github.com/coreruleset/crslang/types"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	rulesetpb "github.com/sentinez/sentinez/api/proto/sentinez/types/ruleset/v1"
)

// IDs of the rules generated from a setting, kept below the CRS range
// (900000-999999) so they never collide with a CRS rule.
const (
	_settingRuleId = 899000
	_scopedRuleId  = 899001
	// _maxScopedRules the IDs left from _scopedRuleId to the CRS range.
	_maxScopedRules = 900000 - _scopedRuleId
)

// DefaultBodyLimitBytes the SecRequestBodyLimit of a setting without one
// (12.5 MiB, the one of the ModSecurity recommended setup), and how much of
// a request body the edge reads for the scripts and the rules.
const DefaultBodyLimitBytes = 13107200

// _flagPrefix of the TX variables of the or groups of the expressions.
const _flagPrefix = "sz_or"

// ErrInvalidSetting a setting value cannot be mapped to a directive.
var ErrInvalidSetting = errors.New("invalid core ruleset setting")

// Setting values end up inside quoted directives, anything that could
// escape the quoting or expand a macro is rejected.
var (
	_methodRe      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	_contentTypeRe = regexp.MustCompile(
		`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*$`,
	)
	_tagRe      = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	_variableRe = regexp.MustCompile(`^[A-Z_]+(:[^\s"'\\,;|]+)?$`)
)

// nolint:lll
var _categoryFlags = map[rulesetpb.Category]Flag{
	rulesetpb.Category_CATEGORY_COMMON_EXCEPTIONS:    ReqCommonExceptions,
	rulesetpb.Category_CATEGORY_METHOD_ENFORCEMENT:   ReqMethodEnforcement,
	rulesetpb.Category_CATEGORY_SCANNER_DETECTION:    ReqScannerDetection,
	rulesetpb.Category_CATEGORY_PROTOCOL_ENFORCEMENT: ReqProtocolEnforcement,
	rulesetpb.Category_CATEGORY_PROTOCOL_ATTACK:      ReqProtocolAttack,
	rulesetpb.Category_CATEGORY_MULTIPART_ATTACK:     ReqMultipartAttack,
	rulesetpb.Category_CATEGORY_LFI:                  ReqAppAttackLFI,
	rulesetpb.Category_CATEGORY_RFI:                  ReqAppAttackRFI,
	rulesetpb.Category_CATEGORY_RCE:                  ReqAppAttackRCE,
	rulesetpb.Category_CATEGORY_PHP:                  ReqAppAttackPHP,
	rulesetpb.Category_CATEGORY_GENERIC:              ReqAppAttackGeneric,
	rulesetpb.Category_CATEGORY_XSS:                  ReqAppAttackXSS,
	rulesetpb.Category_CATEGORY_SQLI:                 ReqAppAttackSQLI,
	rulesetpb.Category_CATEGORY_SESSION_FIXATION:     ReqAppAttackSessionFixation,
	rulesetpb.Category_CATEGORY_JAVA:                 ReqAppAttackJava,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES:        RespDataLeakages,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES_SQL:    RespDataLeakagesSQL,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES_JAVA:   RespDataLeakagesJava,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES_PHP:    RespDataLeakagesPHP,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES_IIS:    RespDataLeakagesIIS,
	rulesetpb.Category_CATEGORY_WEB_SHELLS:           RespWebShells,
	rulesetpb.Category_CATEGORY_DATA_LEAKAGES_RUBY:   RespDataLeakagesRuby,
}

// FlagOf maps the enabled categories to rule group flags, empty = all.
func FlagOf(categories []rulesetpb.Category) Flag {
	var flag Flag

	for _, c := range categories {
		flag |= _categoryFlags[c]
	}

	if flag == 0 {
		return AllCRS
	}

	return flag
}

// Enabled reports whether the mode of crs turns the rule engine on.
func Enabled(crs *rulesetpb.Crs) bool {
	switch crs.GetMode() {
	case rulesetpb.EngineMode_ENGINE_MODE_ON,
		rulesetpb.EngineMode_ENGINE_MODE_DETECTION_ONLY:
		return true
	}

	return false
}

// blockingLevel tx.blocking_paranoia_level, 0 = default (1).
func blockingLevel(s *rulesetpb.Crs) uint32 {
	return max(s.GetParanoiaLevel(), 1)
}

// ruleStates global (not expression scoped) rule state overrides by rule
// ID.
func ruleStates(
	s *rulesetpb.Crs,
) map[uint32]rulesetpb.RuleState {
	states := make(map[uint32]rulesetpb.RuleState, len(s.GetOverrides()))

	for _, o := range s.GetOverrides() {
		if !hasExpr(o.GetExpr()) {
			states[o.GetId()] = o.GetState()
		}
	}

	return states
}

func validateSetting(s *rulesetpb.Crs) error {
	if err := validateRequest(s.GetRequest()); err != nil {
		return err
	}

	for _, e := range s.GetExclusions() {
		if err := validateExclusion(e); err != nil {
			return err
		}
	}

	for _, o := range s.GetOverrides() {
		if err := validateOverride(o); err != nil {
			return err
		}
	}

	return nil
}

func validateRequest(r *rulesetpb.RequestPolicy) error {
	for _, m := range r.GetAllowedMethods() {
		if !_methodRe.MatchString(m) {
			return fmt.Errorf("%w: method %q", ErrInvalidSetting, m)
		}
	}

	for _, ct := range r.GetAllowedContentTypes() {
		if !_contentTypeRe.MatchString(ct) {
			return fmt.Errorf("%w: content type %q", ErrInvalidSetting, ct)
		}
	}

	return nil
}

func validateExclusion(e *rulesetpb.Exclusion) error {
	for _, tag := range e.GetTags() {
		if !_tagRe.MatchString(tag) {
			return fmt.Errorf("%w: tag %q", ErrInvalidSetting, tag)
		}
	}

	for _, t := range e.GetTargets() {
		if !_variableRe.MatchString(t.GetVariable()) {
			return fmt.Errorf(
				"%w: variable %q", ErrInvalidSetting, t.GetVariable(),
			)
		}
	}

	return nil
}

// validateOverride only removing a rule can be scoped to an expression,
// the other states rewrite the rule itself when the rulesets are loaded.
func validateOverride(o *rulesetpb.RuleOverride) error {
	if !hasExpr(o.GetExpr()) {
		return nil
	}

	switch o.GetState() {
	case rulesetpb.RuleState_RULE_STATE_DETECTION_ONLY,
		rulesetpb.RuleState_RULE_STATE_ENABLED:
		return fmt.Errorf(
			"%w: rule %d state %s cannot be scoped to an expression",
			ErrInvalidSetting, o.GetId(), o.GetState(),
		)
	}

	return nil
}

// setupDirectives maps the setting to the directives overriding setup.conf
// plus scoped, its exclusions and overrides scoped to an expression (see
// scopedDirectives). They are loaded after the setup rules and before
// REQUEST-901-INITIALIZATION.
func setupDirectives(
	s *rulesetpb.Crs, scoped []crslang.ChainableDirective,
) string {
	var sb strings.Builder

	engine := "On"
	if s.GetMode() == rulesetpb.EngineMode_ENGINE_MODE_DETECTION_ONLY {
		engine = "DetectionOnly"
	}

	fmt.Fprintf(&sb, "SecRuleEngine %s\n", engine)
	writeRequestPolicy(&sb, s.GetRequest())
	fmt.Fprintf(&sb,
		"SecAction \"id:%d,phase:1,pass,t:none,nolog,%s\"\n",
		_settingRuleId, strings.Join(setupVars(s), ","),
	)
	writeDirectives(&sb, scoped)

	return sb.String()
}

func writeRequestPolicy(sb *strings.Builder, r *rulesetpb.RequestPolicy) {
	if r == nil {
		return
	}

	access := "Off"
	if r.GetBodyAccess() {
		access = "On"
	}

	fmt.Fprintf(sb, "SecRequestBodyAccess %s\n", access)

	limit := r.GetBodyLimitBytes()
	if limit == 0 {
		limit = DefaultBodyLimitBytes
	}

	fmt.Fprintf(sb, "SecRequestBodyLimit %d\n", limit)
}

// setupVars setvar actions overriding the CRS setup variables.
func setupVars(s *rulesetpb.Crs) []string {
	level := blockingLevel(s)
	vars := []string{
		fmt.Sprintf("setvar:tx.blocking_paranoia_level=%d", level),
		fmt.Sprintf(
			"setvar:tx.detection_paranoia_level=%d",
			max(s.GetDetectionParanoiaLevel(), level),
		),
	}

	if t := s.GetThreshold(); t != nil {
		vars = append(vars, thresholdVars(t)...)
	}

	if m := s.GetRequest().GetAllowedMethods(); len(m) > 0 {
		vars = append(vars, fmt.Sprintf(
			"setvar:'tx.allowed_methods=%s'", strings.Join(m, " "),
		))
	}

	if ct := s.GetRequest().GetAllowedContentTypes(); len(ct) > 0 {
		vars = append(vars, fmt.Sprintf(
			"setvar:'tx.allowed_request_content_type=|%s|'",
			strings.Join(ct, "| |"),
		))
	}

	return vars
}

// thresholdVars 0 keeps the threshold of setup.conf.
func thresholdVars(t *rulesetpb.AnomalyThreshold) []string {
	early := 0
	if t.GetEarlyBlocking() {
		early = 1
	}

	vars := []string{fmt.Sprintf("setvar:tx.early_blocking=%d", early)}

	if in := t.GetInbound(); in > 0 {
		vars = append(vars, fmt.Sprintf(
			"setvar:tx.inbound_anomaly_score_threshold=%d", in,
		))
	}

	if out := t.GetOutbound(); out > 0 {
		vars = append(vars, fmt.Sprintf(
			"setvar:tx.outbound_anomaly_score_threshold=%d", out,
		))
	}

	return vars
}

// scopedDirectives the rules applying the exclusions and overrides of s
// scoped to an expression per transaction, with ctl actions; an error
// when an expression cannot be translated, or when they need more rules
// than _maxScopedRules.
func scopedDirectives(
	s *rulesetpb.Crs,
) ([]crslang.ChainableDirective, error) {
	var rules []crslang.ChainableDirective

	add := func(expr *rulepb.Expression, ctls []string) error {
		if !hasExpr(expr) {
			return nil
		}

		scoped, err := scopedRules(_scopedRuleId+len(rules), expr, ctls)
		rules = append(rules, scoped...)

		return err
	}

	for _, e := range s.GetExclusions() {
		if err := add(e.GetExpr(), exclusionCtls(e)); err != nil {
			return nil, err
		}
	}

	for _, o := range s.GetOverrides() {
		if err := add(o.GetExpr(), overrideCtls(o)); err != nil {
			return nil, err
		}
	}

	if n := len(rules); n > _maxScopedRules {
		return nil, fmt.Errorf(
			"%w: expressions need %d rules, more than %d",
			ErrInvalidSetting, n, _maxScopedRules,
		)
	}

	return rules, nil
}

// overrideCtls parameters of the ctl actions applying the override: only
// removing a rule can be scoped, the expression of another state is
// translated for its errors and applies nothing.
func overrideCtls(o *rulesetpb.RuleOverride) []string {
	if o.GetState() != rulesetpb.RuleState_RULE_STATE_DISABLED {
		return nil
	}

	return []string{fmt.Sprintf("ruleRemoveById=%d", o.GetId())}
}

// writeDirectives writes the SecLang of the directives.
func writeDirectives(
	sb *strings.Builder, directives []crslang.ChainableDirective,
) {
	for _, d := range directives {
		sb.WriteString(d.ToSeclang())
	}
}

// scopedRules the rules applying the ctls to the transactions matching
// expr, IDs starting at id: those raising the flags of its or groups, then
// those running the ctls; none without ctls.
func scopedRules(
	id int, expr *rulepb.Expression, ctls []string,
) ([]crslang.ChainableDirective, error) {
	// The ID of the first rule makes the flags unique to the expression.
	r, err := translateExpr(expr, fmt.Sprintf("%s_%d", _flagPrefix, id))
	if err != nil || len(ctls) == 0 {
		return nil, err
	}

	rules := make([]crslang.ChainableDirective, 0, r.size())
	for _, f := range r.flags {
		set := crslang.ActionWithParam{"setvar": "tx." + f.flag + "=1"}
		rules = append(rules,
			chainRule(id+len(rules), f.links, []crslang.Action{set}))
	}

	apply := ctlActions(ctls)
	for _, chain := range r.chains {
		rules = append(rules, chainRule(id+len(rules), chain, apply))
	}

	return rules, nil
}

func ctlActions(ctls []string) []crslang.Action {
	actions := make([]crslang.Action, 0, len(ctls))
	for _, ctl := range ctls {
		actions = append(actions, crslang.ActionWithParam{"ctl": ctl})
	}

	return actions
}

// chainRule chains the links into one rule running the actions when they
// all match. They sit on the last link: the actions of the others
// run as soon as their own link matches.
func chainRule(
	id int, links []*crslang.SecRule, apply []crslang.Action,
) crslang.ChainableDirective {
	if len(links) == 0 {
		action := crslang.NewSecAction()
		action.Transformations.Transformations = []crslang.Transformation{
			crslang.None,
		}
		setHead(action.Metadata, action.Actions, id)
		action.Actions.NonDisruptiveActions = append(
			action.Actions.NonDisruptiveActions, apply...,
		)

		return action
	}

	for i, link := range links[:len(links)-1] {
		link.Actions.FlowActions = []crslang.Action{
			crslang.ActionOnly(crslang.Chain.String()),
		}
		link.ChainedRule = links[i+1]
	}

	setHead(links[0].Metadata, links[0].Actions, id)

	last := links[len(links)-1].Actions
	last.NonDisruptiveActions = append(last.NonDisruptiveActions, apply...)

	return links[0]
}

// setHead ID, phase and actions of the first rule of a chain.
func setHead(
	meta *crslang.SecRuleMetadata, actions *crslang.SeclangActions, id int,
) {
	meta.Id = id
	meta.Phase = "1"
	actions.DisruptiveAction = crslang.ActionOnly(crslang.Pass.String())
	actions.NonDisruptiveActions = []crslang.Action{
		crslang.ActionOnly(crslang.NoLog.String()),
	}
}

// hasExpr reports whether the expression scopes a setting to the requests
// matching it, empty = every request.
func hasExpr(expr *rulepb.Expression) bool {
	return len(expr.GetOrCondition()) > 0
}

// exclusionCtls parameters of the ctl actions applying the exclusion.
func exclusionCtls(e *rulesetpb.Exclusion) []string {
	ctls := make([]string, 0, len(e.GetTags())+len(e.GetTargets()))

	for _, tag := range e.GetTags() {
		ctls = append(ctls, "ruleRemoveByTag="+tag)
	}

	for _, t := range e.GetTargets() {
		ctls = append(ctls, fmt.Sprintf(
			"ruleRemoveTargetById=%d;%s", t.GetRuleId(), t.GetVariable(),
		))
	}

	return ctls
}

// globalDirectives maps the exclusions and overrides without an
// expression to configure-time directives. They change rules already
// defined, so they are loaded after every ruleset; loaded reports whether
// a rule ID is part of the loaded rulesets.
func globalDirectives(
	s *rulesetpb.Crs, loaded func(id uint32) bool,
) string {
	var sb strings.Builder

	for _, e := range s.GetExclusions() {
		if hasExpr(e.GetExpr()) {
			continue
		}

		for _, tag := range e.GetTags() {
			fmt.Fprintf(&sb, "SecRuleRemoveByTag %s\n", tag)
		}

		for _, t := range e.GetTargets() {
			// Updating a rule that is not loaded is a parse error.
			if !loaded(t.GetRuleId()) {
				continue
			}

			fmt.Fprintf(&sb, "SecRuleUpdateTargetById %d \"!%s\"\n",
				t.GetRuleId(), t.GetVariable(),
			)
		}
	}

	for _, o := range s.GetOverrides() {
		if !hasExpr(o.GetExpr()) &&
			o.GetState() == rulesetpb.RuleState_RULE_STATE_DISABLED {
			fmt.Fprintf(&sb, "SecRuleRemoveById %d\n", o.GetId())
		}
	}

	return sb.String()
}
