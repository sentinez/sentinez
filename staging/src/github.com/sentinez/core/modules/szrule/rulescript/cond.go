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

package rulescript

import (
	"fmt"
	"net/netip"

	"github.com/sentinez/core/modules/szscript"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// _sources the script source of each field source.
var _sources = map[rulepb.FieldSource]szscript.Source{
	rulepb.FieldSource_FIELD_SOURCE_PATH:   szscript.SourcePath,
	rulepb.FieldSource_FIELD_SOURCE_METHOD: szscript.SourceMethod,
	rulepb.FieldSource_FIELD_SOURCE_HOST:   szscript.SourceHost,
	rulepb.FieldSource_FIELD_SOURCE_IP:     szscript.SourceIP,
	rulepb.FieldSource_FIELD_SOURCE_HEADER: szscript.SourceHeader,
	rulepb.FieldSource_FIELD_SOURCE_QUERY:  szscript.SourceQuery,
	rulepb.FieldSource_FIELD_SOURCE_BODY:   szscript.SourceBody,
	rulepb.FieldSource_FIELD_SOURCE_JA4:    szscript.SourceJA4,
	rulepb.FieldSource_FIELD_SOURCE_TLS:    szscript.SourceTLS,
}

// _ops the script operator of each operator of a single value. IN, NOT_IN
// and the lists become groups of conditions (listNode).
var _ops = map[rulepb.Operator]szscript.Op{
	rulepb.Operator_OPERATOR_EQ:       szscript.OpEq,
	rulepb.Operator_OPERATOR_NE:       szscript.OpNe,
	rulepb.Operator_OPERATOR_CONTAINS: szscript.OpContains,
	rulepb.Operator_OPERATOR_PREFIX:   szscript.OpPrefix,
	rulepb.Operator_OPERATOR_SUFFIX:   szscript.OpSuffix,
	rulepb.Operator_OPERATOR_GT:       szscript.OpGt,
	rulepb.Operator_OPERATOR_GTE:      szscript.OpGte,
	rulepb.Operator_OPERATOR_LT:       szscript.OpLt,
	rulepb.Operator_OPERATOR_LTE:      szscript.OpLte,
	rulepb.Operator_OPERATOR_MATCHES:  szscript.OpMatches,
}

// _presenceKeys the key, besides the empty one, of the header and query
// conditions checking which fields are present (szrule), not a value.
var _presenceKeys = map[szscript.Source]string{
	szscript.SourceHeader: "header",
	szscript.SourceQuery:  "query",
}

// nodeOf the condition of expr: the edge matches a request when one of
// its or conditions does, an empty expr matching every request.
func nodeOf(expr *rulepb.Expression) (szscript.Node, error) {
	return orNode(expr.GetOrCondition())
}

// orNode the node matching when one of ors does, every request when there
// is none.
func orNode(ors []*rulepb.AndCondition) (szscript.Node, error) {
	if len(ors) == 0 {
		return szscript.All(), nil
	}

	nodes := make([]szscript.Node, 0, len(ors))
	for _, and := range ors {
		n, err := andNode(and)
		if err != nil {
			return szscript.Node{}, err
		}

		nodes = append(nodes, n)
	}

	return szscript.Any(nodes...), nil
}

// andNode the node matching when the rules, the or group and every and
// group of and do.
func andNode(and *rulepb.AndCondition) (szscript.Node, error) {
	nodes := make([]szscript.Node, 0, len(and.GetRules())+1)

	for _, r := range and.GetRules() {
		n, err := condNode(r.GetCondition())
		if err != nil {
			return szscript.Node{}, err
		}

		nodes = append(nodes, n)
	}

	if len(and.GetOrCondition()) > 0 {
		n, err := orNode(and.GetOrCondition())
		if err != nil {
			return szscript.Node{}, err
		}

		nodes = append(nodes, n)
	}

	for _, sub := range and.GetAndCondition() {
		n, err := andNode(sub)
		if err != nil {
			return szscript.Node{}, err
		}

		nodes = append(nodes, n)
	}

	return szscript.All(nodes...), nil
}

// condNode the node of c: one condition, or the group of a list of values
// matched one of (EQ, IN) or none of (NE, NOT_IN).
func condNode(c *rulepb.Condition) (szscript.Node, error) {
	if c == nil {
		return szscript.Node{}, errNoCondition
	}

	field, err := fieldOf(c)
	if err != nil {
		return szscript.Node{}, err
	}

	if isPresence(field.Source, c.GetKey()) {
		return presenceNode(field.Source, c)
	}

	if list := c.GetValue().GetListValue(); list != nil {
		return listNode(field, c.GetOperator(), list.GetValues())
	}

	return single(field, c)
}

// fieldOf the source and key c reads.
func fieldOf(c *rulepb.Condition) (szscript.Cond, error) {
	src, ok := _sources[c.GetSource()]
	if !ok {
		return szscript.Cond{}, unsupported("source %s", c.GetSource())
	}

	field := szscript.Cond{Source: src}
	if src.Keyed() && !isPresence(src, c.GetKey()) {
		field.Key = c.GetKey()
	}

	return field, nil
}

// isPresence whether the condition of src keyed by key checks which
// fields the request has.
func isPresence(src szscript.Source, key string) bool {
	return src.Keyed() && (key == "" || key == _presenceKeys[src])
}

func single(field szscript.Cond, c *rulepb.Condition,
) (szscript.Node, error) {
	v, ok := c.GetValue().GetKind().(*structpb.Value_StringValue)
	if !ok {
		return szscript.Node{}, unsupported("value of %s: not a string",
			c.GetSource())
	}

	op, ok := _ops[c.GetOperator()]
	if !ok {
		return szscript.Node{}, unsupported("operator %s", c.GetOperator())
	}

	field.Op, field.Value = op, v.StringValue
	if field.Source == szscript.SourceIP {
		field.Op, ok = ipOp(op, v.StringValue)
		if !ok {
			return szscript.Node{}, unsupported("ip %s", c.GetOperator())
		}
	}

	return szscript.Leaf(field), nil
}

// ipOp the op of an ip condition: szrule reads a value that parses as a
// CIDR prefix as one (matchIP), and compares with EQ and NE only.
func ipOp(op szscript.Op, value string) (szscript.Op, bool) {
	_, err := netip.ParsePrefix(value)
	cidr := err == nil
	switch {
	case op == szscript.OpEq && cidr:
		return szscript.OpWithin, true
	case op == szscript.OpNe && cidr:
		return szscript.OpNotWithin, true
	}

	return op, op == szscript.OpEq || op == szscript.OpNe
}

// presenceNode the node of a presence condition of src: the request has
// the named field, or each of a list of them (EQ, IN), or none (NE,
// NOT_IN).
func presenceNode(src szscript.Source, c *rulepb.Condition,
) (szscript.Node, error) {
	op := szscript.OpExists
	switch c.GetOperator() {
	case _ne, _notIn:
		op = szscript.OpAbsent
	case _eq, _in:
	default:
		return szscript.Node{}, unsupported("presence %s", c.GetOperator())
	}

	values := []*structpb.Value{c.GetValue()}
	if list := c.GetValue().GetListValue(); list != nil {
		values = list.GetValues()
	}

	nodes := make([]szscript.Node, 0, len(values))
	for _, v := range values {
		name := v.GetStringValue()
		if name == "" {
			return szscript.Node{}, unsupported("presence of %v", v)
		}

		nodes = append(nodes, szscript.Leaf(
			szscript.Cond{Source: src, Key: name, Op: op}))
	}

	return szscript.All(nodes...), nil
}

func unsupported(format string, args ...any) error {
	return fmt.Errorf("%w: "+format,
		append([]any{szscript.ErrNotDeclarative}, args...)...)
}

// _sourcePbs and _opPbs the field source and operator of each script
// one: _sources and _ops inverted.
var (
	_sourcePbs = invert(_sources)
	_opPbs     = invert(_ops)
)

// condPb the condition of c.
func condPb(c szscript.Cond) *rulepb.Condition {
	cond := &rulepb.Condition{
		Source:   _sourcePbs[c.Source],
		Key:      c.Key,
		Operator: _opPbs[c.Op],
		Value:    structpb.NewStringValue(c.Value),
	}

	switch c.Op {
	case szscript.OpWithin, szscript.OpExists:
		cond.Operator = _eq
	case szscript.OpNotWithin, szscript.OpAbsent:
		cond.Operator = _ne
	}

	if c.Op == szscript.OpExists || c.Op == szscript.OpAbsent {
		// the name of the field is the value of a condition without key
		cond.Key, cond.Value = "", structpb.NewStringValue(c.Key)
	}

	return cond
}

func invert[K, V comparable](m map[K]V) map[V]K {
	out := make(map[V]K, len(m))
	for k, v := range m {
		out[v] = k
	}

	return out
}
