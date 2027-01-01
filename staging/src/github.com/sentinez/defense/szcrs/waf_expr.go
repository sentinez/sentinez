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
	"fmt"
	"regexp"
	"strings"

	crslang "github.com/coreruleset/crslang/types"
	"github.com/sentinez/defense/szrule"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// Operands end up inside quoted directives, see the setting regexps.
var _fieldKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// _maxOperand the bytes of a list one rule compares to: its line, with the
// variable and the actions, stays well under _maxLine.
const _maxOperand = _maxLine / 2

// exprTarget what a condition is matched against: a variable, or the
// key of a collection.
type exprTarget struct {
	variable   crslang.VariableName
	collection crslang.CollectionName
	key        string
	count      bool // number of values instead of the values
}

// flagChain a chain raising the TX flag of an or group when it matches.
type flagChain struct {
	flag  string
	links []*crslang.SecRule
}

// exprRules the SecLang form of an expression. It matches when any of the
// chains does, a chain matching when all its links do. The flags are the
// chains of the or groups below the top one, loaded before the chains
// reading them.
type exprRules struct {
	flags  []flagChain
	chains [][]*crslang.SecRule
}

func (r exprRules) size() int {
	return len(r.flags) + len(r.chains)
}

// exprTranslator translates one expression. SecLang chains only and, so
// each alternative of an or group is a chain of its own raising the flag
// of the group: the rules grow linearly with the expression.
type exprTranslator struct {
	prefix string // of the flags, unique to the expression
	groups int
	flags  []flagChain
}

// translateExpr translates the expression to SecLang, the names of its TX
// flags starting with prefix. An empty expression is a single empty chain,
// matching every request.
func translateExpr(
	expr *secpb.Expression, prefix string,
) (exprRules, error) {
	t := &exprTranslator{prefix: prefix}

	chains, err := t.alternatives(expr.GetOrCondition())
	if err != nil {
		return exprRules{}, err
	}

	return exprRules{flags: t.flags, chains: chains}, nil
}

// alternatives one chain per member of the or group.
func (t *exprTranslator) alternatives(
	or []*secpb.AndCondition,
) ([][]*crslang.SecRule, error) {
	if len(or) == 0 {
		return [][]*crslang.SecRule{nil}, nil
	}

	chains := make([][]*crslang.SecRule, 0, len(or))

	for _, and := range or {
		links, err := t.links(and)
		if err != nil {
			return nil, err
		}

		chains = append(chains, links)
	}

	return chains, nil
}

// links the rules that all match when and does: those of its conditions,
// of its or group and of each of its and groups.
func (t *exprTranslator) links(
	and *secpb.AndCondition,
) ([]*crslang.SecRule, error) {
	var links []*crslang.SecRule

	for _, r := range and.GetRules() {
		own, err := t.conditionLinks(r.GetCondition())
		if err != nil {
			return nil, err
		}

		links = append(links, own...)
	}

	group, err := t.group(and.GetOrCondition())
	if err != nil {
		return nil, err
	}

	links = append(links, group...)

	for _, sub := range and.GetAndCondition() {
		more, err := t.links(sub)
		if err != nil {
			return nil, err
		}

		links = append(links, more...)
	}

	return links, nil
}

// group the links matching when any member of the or group does. A single
// member needs no flag, its links are the group's.
func (t *exprTranslator) group(
	or []*secpb.AndCondition,
) ([]*crslang.SecRule, error) {
	switch len(or) {
	case 0:
		return nil, nil
	case 1:
		return t.links(or[0])
	}

	chains, err := t.alternatives(or)
	if err != nil {
		return nil, err
	}

	return t.flagged(chains), nil
}

// flagged the link matching when any of the chains does: each raises the
// flag it reads.
func (t *exprTranslator) flagged(
	chains [][]*crslang.SecRule,
) []*crslang.SecRule {
	// Numbered after the groups nested in this one.
	flag := fmt.Sprintf("%s_%d", t.prefix, t.groups)
	t.groups++

	for _, links := range chains {
		t.flags = append(t.flags, flagChain{flag: flag, links: links})
	}

	target := exprTarget{collection: crslang.TX, key: flag}
	op := crslang.Operator{Name: crslang.Eq, Value: "1"}

	return []*crslang.SecRule{newLink(target, op)}
}

// listLinks the links comparing target to the members of a list, joined by
// sep in the operands operand makes. A list too long for one rule is split
// over several: target is in the list when any of them matches, and not in
// it (op negated) when they all do.
func (t *exprTranslator) listLinks(
	target exprTarget, op crslang.Operator, values []string, sep string,
	operand func(joined string) string,
) []*crslang.SecRule {
	var links []*crslang.SecRule
	for _, joined := range joinSplit(values, sep, _maxOperand) {
		op.Value = operand(joined)
		links = append(links, newLink(target, op))
	}

	if op.Negate || len(links) == 1 {
		return links
	}

	chains := make([][]*crslang.SecRule, 0, len(links))
	for _, link := range links {
		chains = append(chains, []*crslang.SecRule{link})
	}

	return t.flagged(chains)
}

// joinSplit joins the values with sep into strings of size bytes at most,
// but for a value longer than that, alone in its own.
func joinSplit(values []string, sep string, size int) []string {
	var (
		out []string
		sb  strings.Builder
	)

	for _, v := range values {
		if sb.Len() > 0 && sb.Len()+len(sep)+len(v) > size {
			out = append(out, sb.String())
			sb.Reset()
		}

		if sb.Len() > 0 {
			sb.WriteString(sep)
		}

		sb.WriteString(v)
	}

	return append(out, sb.String())
}

// conditionLinks the rules that all match when the condition does.
func (t *exprTranslator) conditionLinks(
	c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	switch c.GetSource() {
	case secpb.FieldSource_FIELD_SOURCE_PATH:
		return stringLink(
			exprTarget{variable: crslang.REQUEST_FILENAME}, c,
		)
	case secpb.FieldSource_FIELD_SOURCE_HOST:
		return hostLink(c)
	case secpb.FieldSource_FIELD_SOURCE_METHOD:
		return t.valueLink(exprTarget{variable: crslang.REQUEST_METHOD}, c)
	case secpb.FieldSource_FIELD_SOURCE_IP:
		return t.ipLink(c)
	case secpb.FieldSource_FIELD_SOURCE_HEADER:
		return t.fieldLinks(crslang.REQUEST_HEADERS, c)
	case secpb.FieldSource_FIELD_SOURCE_QUERY:
		return t.fieldLinks(crslang.ARGS_GET, c)
	}

	// The body, the JA4 fingerprint and the TLS state, key exchange
	// included, are not variables of the rule engine in the request
	// headers phase.
	return nil, fmt.Errorf(
		"%w: expression source %s", ErrInvalidSetting, c.GetSource(),
	)
}

// fieldLinks a header or a query argument: without a key the condition
// is on the presence of the fields named by the value. A rule has
// nothing to match on a missing field, so a negated comparison of its
// value (ne, not in) only matches when the field is present.
func (t *exprTranslator) fieldLinks(
	collection crslang.CollectionName, c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	if key := c.GetKey(); key != "" {
		if !_fieldKeyRe.MatchString(key) {
			return nil, fmt.Errorf(
				"%w: expression key %q", ErrInvalidSetting, key,
			)
		}

		target := exprTarget{collection: collection, key: key}

		return t.valueLink(target, c)
	}

	return presenceLinks(collection, c)
}

func presenceLinks(
	collection crslang.CollectionName, c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	keys, err := presenceKeys(c)
	if err != nil {
		return nil, err
	}

	// "@gt 0" = present, "@eq 0" = absent.
	op := crslang.Operator{Name: crslang.Gt, Value: "0"}
	if negated(c.GetOperator()) {
		op.Name = crslang.Eq
	}

	links := make([]*crslang.SecRule, 0, len(keys))
	for _, key := range keys {
		target := exprTarget{collection: collection, key: key, count: true}
		links = append(links, newLink(target, op))
	}

	return links, nil
}

// presenceKeys a list is only in (all present) or not in (all absent).
func presenceKeys(c *secpb.Condition) ([]string, error) {
	keys := []string{c.GetValue().GetStringValue()}

	if list := c.GetValue().GetListValue(); list != nil {
		if !membership(c.GetOperator()) {
			return nil, operatorError(c)
		}

		keys = stringValues(list)
	}

	if len(keys) == 0 {
		return nil, operatorError(c)
	}

	for _, key := range keys {
		if !_fieldKeyRe.MatchString(key) {
			return nil, fmt.Errorf(
				"%w: expression key %q", ErrInvalidSetting, key,
			)
		}
	}

	return keys, nil
}

// valueLink a value compared to a string, or to the members of a list.
func (t *exprTranslator) valueLink(
	target exprTarget, c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	list := c.GetValue().GetListValue()
	if list == nil && !membership(c.GetOperator()) {
		return stringLink(target, c)
	}

	values := stringValues(list)
	if len(values) == 0 {
		return nil, operatorError(c)
	}

	quoted := make([]string, 0, len(values))
	for _, v := range values {
		if err := validateOperand(v); err != nil {
			return nil, err
		}

		quoted = append(quoted, regexp.QuoteMeta(v))
	}

	op := crslang.Operator{
		Name: crslang.Rx, Negate: negated(c.GetOperator()),
	}

	return t.listLinks(target, op, quoted, "|", func(s string) string {
		// \A and \z: the rx operator of the rule engine is multi-line.
		return `\A(?:` + s + `)\z`
	}), nil
}

// hostLink the host as processRequestHeader (szruleset) gives it to the
// rule engine: normalized, so is the value.
func hostLink(c *secpb.Condition) ([]*crslang.SecRule, error) {
	value := szrule.HostValue(
		c.GetOperator(), c.GetValue().GetStringValue(),
	)

	return stringLink(
		exprTarget{variable: crslang.SERVER_NAME},
		&secpb.Condition{
			Source:   c.GetSource(),
			Operator: c.GetOperator(),
			Value:    structpb.NewStringValue(value),
		},
	)
}

func stringLink(
	target exprTarget, c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	value := c.GetValue().GetStringValue()
	if err := validateOperand(value); err != nil {
		return nil, err
	}

	op := crslang.Operator{Value: value}

	switch c.GetOperator() {
	case secpb.Operator_OPERATOR_EQ:
		op.Name = crslang.StrEq
	case secpb.Operator_OPERATOR_NE:
		op.Name, op.Negate = crslang.StrEq, true
	case secpb.Operator_OPERATOR_CONTAINS:
		op.Name = crslang.Contains
	case secpb.Operator_OPERATOR_PREFIX:
		op.Name = crslang.BeginsWith
	case secpb.Operator_OPERATOR_SUFFIX:
		op.Name = crslang.EndsWith
	case secpb.Operator_OPERATOR_MATCHES:
		if _, err := regexp.Compile(value); err != nil {
			return nil, fmt.Errorf(
				"%w: expression regex %q", ErrInvalidSetting, value,
			)
		}

		// The rx operator prepends (?sm): "^" would also match after a
		// newline of the path. Undone, the pattern means what it does in
		// the expression of a secrule.
		op.Name, op.Value = crslang.Rx, "(?-sm:"+value+")"
	default:
		return nil, operatorError(c)
	}

	return []*crslang.SecRule{newLink(target, op)}, nil
}

// ipLink the client address against addresses and CIDR blocks.
func (t *exprTranslator) ipLink(
	c *secpb.Condition,
) ([]*crslang.SecRule, error) {
	values := []string{c.GetValue().GetStringValue()}
	if membership(c.GetOperator()) {
		values = stringValues(c.GetValue().GetListValue())
	}

	switch c.GetOperator() {
	case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_NE,
		secpb.Operator_OPERATOR_IN, secpb.Operator_OPERATOR_NOT_IN:
	default:
		return nil, operatorError(c)
	}

	if len(values) == 0 {
		return nil, operatorError(c)
	}

	for _, v := range values {
		if !szrule.ValidIP(v) {
			return nil, fmt.Errorf(
				"%w: expression address %q", ErrInvalidSetting, v,
			)
		}
	}

	op := crslang.Operator{
		Name: crslang.IpMatch, Negate: negated(c.GetOperator()),
	}
	target := exprTarget{variable: crslang.REMOTE_ADDR}

	return t.listLinks(target, op, values, ",",
		func(s string) string { return s }), nil
}

func newLink(target exprTarget, op crslang.Operator) *crslang.SecRule {
	rule := crslang.NewSecRule()
	rule.Operator = op
	rule.Transformations.Transformations = []crslang.Transformation{
		crslang.None,
	}

	if target.key == "" {
		rule.Variables = []crslang.Variable{{Name: target.variable}}
		return rule
	}

	rule.Collections = []crslang.Collection{{
		Name:      target.collection,
		Arguments: []string{target.key},
		Count:     target.count,
	}}

	return rule
}

func membership(op secpb.Operator) bool {
	return op == secpb.Operator_OPERATOR_IN ||
		op == secpb.Operator_OPERATOR_NOT_IN
}

func negated(op secpb.Operator) bool {
	return op == secpb.Operator_OPERATOR_NE ||
		op == secpb.Operator_OPERATOR_NOT_IN
}

func stringValues(list *structpb.ListValue) []string {
	values := make([]string, 0, len(list.GetValues()))
	for _, v := range list.GetValues() {
		values = append(values, v.GetStringValue())
	}

	return values
}

// validateOperand rejects what could escape the quoting of a directive
// or expand a macro.
func validateOperand(s string) error {
	bad := s == "" || strings.HasSuffix(s, `\`) ||
		strings.Contains(s, "%{") ||
		strings.ContainsFunc(s, func(r rune) bool {
			return r == '"' || r < 0x20 || r == 0x7f
		})
	if bad {
		return fmt.Errorf("%w: expression value %q", ErrInvalidSetting, s)
	}

	return nil
}

func operatorError(c *secpb.Condition) error {
	return fmt.Errorf("%w: expression %s %s on %s",
		ErrInvalidSetting, c.GetOperator(), valueKind(c), c.GetSource(),
	)
}

func valueKind(c *secpb.Condition) string {
	if c.GetValue().GetListValue() != nil {
		return "list"
	}

	return "value"
}
