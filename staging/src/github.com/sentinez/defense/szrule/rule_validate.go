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

package szrule

import (
	"errors"
	"fmt"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sentinez/common/szdef/presence"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/szscript"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// ErrInvalidCondition a condition of an expression is outside of Schema.
var ErrInvalidCondition = errors.New("invalid condition")

const (
	// Groups nested deeper are rejected: the evaluator recurses on them.
	_maxDepth = 8
	// Longest key or value, in bytes.
	_maxValueLen = 4096
	// Most items of a list value.
	_maxListLen = 256
	// Most conditions of an expression, all its groups together: as many
	// as its script may hold.
	_maxConditions = szscript.MaxConditions
)

// ValidateExpression checks every condition of expr against Schema, and
// that it holds _maxConditions at most. The error wraps
// ErrInvalidCondition and starts with the JSON path of the first invalid
// condition, e.g. "orCondition[0].rules[1]". An empty expression is
// valid: it matches every request.
func ValidateExpression(expr *secpb.Expression) error {
	return validateExpr(expr, ValidateCondition)
}

// ValidateScripted ValidateExpression for an expression converted from a
// rule script, where ctx:query("query") == "a" is not ambiguous: a script
// checks the presence of a field with ctx:has_query. An empty group is a
// return without condition.
func ValidateScripted(expr *secpb.Expression) error {
	groups := slices.DeleteFunc(slices.Clone(expr.GetOrCondition()),
		func(g *secpb.AndCondition) bool { return proto.Size(g) == 0 })

	return validateExpr(&secpb.Expression{OrCondition: groups},
		validateSchema)
}

// checkFunc checks a condition.
type checkFunc func(c *secpb.Condition) error

func validateExpr(expr *secpb.Expression, check checkFunc) error {
	err := validateOr(expr.GetOrCondition(), "orCondition", 1, check)
	if err != nil {
		return err
	}

	// the groups are no deeper than _maxDepth here: counting recurses
	if n := countOr(expr.GetOrCondition()); n > _maxConditions {
		return conditionErrorf("%d conditions, at most %d", n,
			_maxConditions)
	}

	return nil
}

// countOr the conditions of the groups or, nested ones included.
func countOr(or []*secpb.AndCondition) int {
	n := 0
	for _, and := range or {
		n += len(and.GetRules()) + countOr(and.GetOrCondition()) +
			countOr(and.GetAndCondition())
	}

	return n
}

// ValidateCondition checks c against Schema: a known source, the key of
// one of its variants, an operator of that variant and a value of the
// kind of that operator. The error wraps ErrInvalidCondition.
func ValidateCondition(c *secpb.Condition) error {
	// the edge migrates it when it loads the rule
	if presence.IsLegacy(c) {
		return conditionErrorf("the key %q with %q is ambiguous: leave the "+
			"key empty to check the presence of fields, or compare the "+
			"value with %q", c.GetKey(), operatorName(c.GetOperator()),
			operatorName(secpb.Operator_OPERATOR_MATCHES))
	}

	return validateSchema(c)
}

func validateSchema(c *secpb.Condition) error {
	if c == nil {
		return conditionErrorf("missing")
	}

	src, ok := findSource(c.GetSource())
	if !ok {
		return conditionErrorf("unsupported source %q",
			c.GetSource().String())
	}

	v, err := src.variantFor(c.GetKey())
	if err != nil {
		return err
	}

	op, ok := v.operator(c.GetOperator())
	if !ok {
		return conditionErrorf("operator %q does not apply to %s",
			operatorName(c.GetOperator()), describe(src, v))
	}

	return op.validate(src.source, c.GetValue())
}

func validateOr(or []*secpb.AndCondition, path string, depth int,
	check checkFunc) error {

	if len(or) > 0 && depth > _maxDepth {
		return fmt.Errorf("%s: %w: groups nested deeper than %d",
			path, ErrInvalidCondition, _maxDepth)
	}

	for i, and := range or {
		p := path + "[" + strconv.Itoa(i) + "]"
		if err := validateAnd(and, p, depth, check); err != nil {
			return err
		}
	}

	return nil
}

func validateAnd(and *secpb.AndCondition, path string, depth int,
	check checkFunc) error {

	if len(and.GetRules()) == 0 && len(and.GetOrCondition()) == 0 &&
		len(and.GetAndCondition()) == 0 {
		return fmt.Errorf("%s: %w: empty group", path, ErrInvalidCondition)
	}

	for i, rule := range and.GetRules() {
		if err := check(rule.GetCondition()); err != nil {
			return fmt.Errorf("%s.rules[%d]: %w", path, i, err)
		}
	}

	err := validateOr(and.GetOrCondition(), path+".orCondition", depth+1,
		check)
	if err != nil {
		return err
	}

	// the and groups are the or groups of the same level: they nest
	// one deeper as well
	return validateOr(and.GetAndCondition(), path+".andCondition", depth+1,
		check)
}

// variantFor the variant of the key: the one of its key mode, checked
// when the variant names a field.
func (s sourceSpec) variantFor(key string) (variant, error) {
	mode := _keyRequired
	if key == "" {
		mode = _keyNone
	}

	i := slices.IndexFunc(s.variants, func(v variant) bool {
		return v.key == mode
	})
	switch {
	case i < 0 && key == "":
		return variant{}, conditionErrorf("%s requires a key",
			sourceName(s.source))
	case i < 0:
		return variant{}, conditionErrorf("%s takes no key, got %q",
			sourceName(s.source), key)
	}

	v := s.variants[i]
	if mode == _keyNone {
		return v, nil
	}

	if err := validName(s.source, key); err != nil {
		return v, conditionErrorf("key: %v", err)
	}

	return v, nil
}

// validate the value of a condition: a string, or a list of strings for
// a list operator, the type the matchers read.
func (o operatorSpec) validate(source secpb.FieldSource,
	value *structpb.Value) error {

	var err error
	if o.list {
		err = o.checkList(source, value)
	} else {
		err = o.checkScalar(source, value)
	}

	if err != nil {
		return conditionErrorf("operator %q: %v", operatorName(o.op), err)
	}

	return nil
}

func (o operatorSpec) checkScalar(source secpb.FieldSource,
	value *structpb.Value) error {

	s, ok := value.GetKind().(*structpb.Value_StringValue)
	if !ok {
		return errors.New("the value must be a string")
	}

	return o.check(source, s.StringValue)
}

func (o operatorSpec) checkList(source secpb.FieldSource,
	value *structpb.Value) error {

	list, ok := value.GetKind().(*structpb.Value_ListValue)
	if !ok {
		return errors.New("the value must be a list of strings")
	}

	items := list.ListValue.GetValues()
	if len(items) == 0 || len(items) > _maxListLen {
		return fmt.Errorf("the list must have 1 to %d values, got %d",
			_maxListLen, len(items))
	}

	for i, item := range items {
		s, ok := item.GetKind().(*structpb.Value_StringValue)
		if !ok {
			return fmt.Errorf("value %d is not a string", i)
		}

		if err := o.check(source, s.StringValue); err != nil {
			return fmt.Errorf("value %d: %w", i, err)
		}
	}

	return nil
}

func (o operatorSpec) check(source secpb.FieldSource, s string) error {
	if s == "" && o.empty {
		return nil
	}

	if s == "" || len(s) > _maxValueLen {
		return fmt.Errorf("the value must be 1 to %d bytes", _maxValueLen)
	}

	return o.checkType(source, s)
}

func (o operatorSpec) checkType(source secpb.FieldSource, s string) error {
	switch o.typ {
	case _typeNumber:
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("%q is not a number", s)
		}
	case _typeRegex:
		if _, err := regexp.Compile(s); err != nil {
			return fmt.Errorf("%q is not a regular expression", s)
		}
	case _typeIp:
		if _, err := szhttp.ParsePrefix(s); err != nil {
			return fmt.Errorf("%q is not an IP address or prefix", s)
		}
	case _typeEnum:
		if !slices.Contains(o.enum, s) {
			return fmt.Errorf("%q is not one of %s",
				s, strings.Join(o.enum, ", "))
		}
	case _typeName:
		return validName(source, s)
	}

	return nil
}

// validName a header name is a token (RFC 9110), a query parameter any
// text without control characters.
func validName(source secpb.FieldSource, s string) error {
	if s == "" || len(s) > _maxValueLen {
		return fmt.Errorf("the name must be 1 to %d bytes", _maxValueLen)
	}

	valid := isQueryChar
	if source == secpb.FieldSource_FIELD_SOURCE_HEADER {
		valid = isTokenChar
	}

	if strings.IndexFunc(s, func(r rune) bool { return !valid(r) }) >= 0 {
		return fmt.Errorf("%q is not a valid %s name", s, sourceName(source))
	}

	return nil
}

// isTokenChar the characters of a header name, RFC 9110 token.
func isTokenChar(r rune) bool {
	return r < utf8.RuneSelf && bytesconv.ValidHeaderFieldNameTable[r] != 0
}

func isQueryChar(r rune) bool {
	return r >= 0x20 && r != 0x7f
}

// ValidIP reports whether s is an IP address or a CIDR prefix, as the
// ipMatch operator of the WAF reads them. A condition also rejects the
// IPv4-mapped prefixes szhttp.ParsePrefix does.
func ValidIP(s string) bool {
	if _, err := netip.ParseAddr(s); err == nil {
		return true
	}

	_, err := netip.ParsePrefix(s)

	return err == nil
}

// describe the source, with the variant when the source has several.
func describe(s sourceSpec, v variant) string {
	if len(s.variants) < 2 {
		return sourceName(s.source)
	}

	return sourceName(s.source) + " " + v.name
}

func sourceName(s secpb.FieldSource) string {
	return enumName(s.String(), _sourcePrefix)
}

func operatorName(o secpb.Operator) string {
	return enumName(o.String(), _operatorPrefix)
}

func conditionErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s",
		ErrInvalidCondition, fmt.Sprintf(format, args...))
}
