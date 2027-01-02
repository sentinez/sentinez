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
	"slices"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// The schema of the conditions: for each source, the key it takes and the
// operators and values the matchers of rule_match.go evaluate. It is the
// only place listing them: ValidateExpression checks a condition against
// it, Schema hands it to the console. Keep it in step with the matchers.

// Names of the variants of a source.
const (
	// The source has a single value, or the key names the field to read.
	_variantValue = "value"
	// Without a key: whether the request has the named headers or query
	// parameters.
	_variantPresence = "presence"
)

type operatorSpec struct {
	op   secpb.Operator
	typ  secpb.ValueType
	list bool
	enum []string
	// empty whether the value may be "", the one of an absent field. The
	// console does not offer it: presence conditions say the same.
	empty bool
}

type variant struct {
	name string
	key  secpb.KeyMode
	ops  []operatorSpec
}

type sourceSpec struct {
	source   secpb.FieldSource
	variants []variant
}

const (
	_typeString = secpb.ValueType_VALUE_TYPE_STRING
	_typeNumber = secpb.ValueType_VALUE_TYPE_NUMBER
	_typeRegex  = secpb.ValueType_VALUE_TYPE_REGEX
	_typeIp     = secpb.ValueType_VALUE_TYPE_IP
	_typeEnum   = secpb.ValueType_VALUE_TYPE_ENUM
	_typeName   = secpb.ValueType_VALUE_TYPE_NAME

	_keyNone     = secpb.KeyMode_KEY_MODE_NONE
	_keyRequired = secpb.KeyMode_KEY_MODE_REQUIRED
)

var (
	// The methods matchSourceMethod compares byte for byte.
	_methods = []string{
		"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE",
		"OPTIONS", "CONNECT", "TRACE",
	}

	// The text comparisons of matchBytes and matchString.
	_textOps = []operatorSpec{
		scalar(secpb.Operator_OPERATOR_EQ, _typeString),
		scalar(secpb.Operator_OPERATOR_NE, _typeString),
		scalar(secpb.Operator_OPERATOR_CONTAINS, _typeString),
		scalar(secpb.Operator_OPERATOR_PREFIX, _typeString),
		scalar(secpb.Operator_OPERATOR_SUFFIX, _typeString),
		scalar(secpb.Operator_OPERATOR_MATCHES, _typeRegex),
	}

	// The numeric comparisons of matchNumber.
	_numberOps = []operatorSpec{
		scalar(secpb.Operator_OPERATOR_GT, _typeNumber),
		scalar(secpb.Operator_OPERATOR_GTE, _typeNumber),
		scalar(secpb.Operator_OPERATOR_LT, _typeNumber),
		scalar(secpb.Operator_OPERATOR_LTE, _typeNumber),
	}

	// The comparisons of matchBool.
	_boolOps = []operatorSpec{
		enumOp(secpb.Operator_OPERATOR_EQ, "true", "false"),
		enumOp(secpb.Operator_OPERATOR_NE, "true", "false"),
	}

	// The sources, in the order the console lists them.
	_sources = []sourceSpec{
		{
			source:   secpb.FieldSource_FIELD_SOURCE_HEADER,
			variants: keyedVariants(),
		},
		{
			source:   secpb.FieldSource_FIELD_SOURCE_QUERY,
			variants: keyedVariants(),
		},
		plain(secpb.FieldSource_FIELD_SOURCE_PATH, _textOps...),
		plain(secpb.FieldSource_FIELD_SOURCE_BODY, orEmpty(_textOps)...),
		plain(
			secpb.FieldSource_FIELD_SOURCE_IP,
			membershipOps(_typeIp, nil)...,
		),
		plain(secpb.FieldSource_FIELD_SOURCE_JA4, _textOps...),
		plain(secpb.FieldSource_FIELD_SOURCE_TLS, _boolOps...),
		plain(
			secpb.FieldSource_FIELD_SOURCE_TLS_GROUP,
			membershipOps(_typeString, nil)...,
		),
		plain(secpb.FieldSource_FIELD_SOURCE_TLS_PQC, _boolOps...),
		plain(
			secpb.FieldSource_FIELD_SOURCE_METHOD,
			membershipOps(_typeEnum, _methods)...,
		),
		plain(secpb.FieldSource_FIELD_SOURCE_HOST, _textOps...),
	}
)

// Schema returns the conditions ValidateExpression accepts. The result is
// a new message on each call: the caller may change it.
func Schema() *secpb.ConditionSchema {
	sources := make([]*secpb.SourceSpec, 0, len(_sources))
	for _, s := range _sources {
		sources = append(sources, s.proto())
	}

	return &secpb.ConditionSchema{Sources: sources}
}

func (s sourceSpec) proto() *secpb.SourceSpec {
	variants := make([]*secpb.SourceVariant, 0, len(s.variants))
	for _, v := range s.variants {
		ops := make([]*secpb.OperatorSpec, 0, len(v.ops))
		for _, o := range v.ops {
			ops = append(ops, &secpb.OperatorSpec{
				Operator:   o.op,
				ValueType:  o.typ,
				List:       o.list,
				EnumValues: slices.Clone(o.enum),
			})
		}

		variants = append(variants, &secpb.SourceVariant{
			Name:      v.name,
			KeyMode:   v.key,
			Operators: ops,
		})
	}

	return &secpb.SourceSpec{Source: s.source, Variants: variants}
}

// keyedVariants the variants of the header and query sources: the value
// of a named field, or the presence of fields when there is no key.
func keyedVariants() []variant {
	value := slices.Concat(_textOps, _numberOps, []operatorSpec{
		list(secpb.Operator_OPERATOR_IN, _typeString, nil),
		list(secpb.Operator_OPERATOR_NOT_IN, _typeString, nil),
	})

	return []variant{
		{name: _variantValue, key: _keyRequired, ops: orEmpty(value)},
		{
			name: _variantPresence,
			key:  _keyNone,
			ops:  membershipOps(_typeName, nil),
		},
	}
}

// plain a source without a key: it has a single variant.
func plain(source secpb.FieldSource, ops ...operatorSpec) sourceSpec {
	return sourceSpec{source: source, variants: valueVariant(ops...)}
}

// valueVariant the single variant of a source without a key.
func valueVariant(ops ...operatorSpec) []variant {
	return []variant{{name: _variantValue, key: _keyNone, ops: ops}}
}

// membershipOps EQ and NE to a value, IN and NOT_IN a list of values.
func membershipOps(typ secpb.ValueType, enum []string) []operatorSpec {
	return []operatorSpec{
		{op: secpb.Operator_OPERATOR_EQ, typ: typ, enum: enum},
		{op: secpb.Operator_OPERATOR_NE, typ: typ, enum: enum},
		list(secpb.Operator_OPERATOR_IN, typ, enum),
		list(secpb.Operator_OPERATOR_NOT_IN, typ, enum),
	}
}

// orEmpty a copy of ops whose equalities take "" too: the source may be
// absent from the request, and compares as empty then.
func orEmpty(ops []operatorSpec) []operatorSpec {
	ops = slices.Clone(ops)
	for i := range ops {
		switch ops[i].op {
		case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_NE,
			secpb.Operator_OPERATOR_IN, secpb.Operator_OPERATOR_NOT_IN:
			ops[i].empty = true
		}
	}

	return ops
}

func scalar(op secpb.Operator, typ secpb.ValueType) operatorSpec {
	return operatorSpec{op: op, typ: typ}
}

func list(op secpb.Operator, typ secpb.ValueType,
	enum []string) operatorSpec {

	return operatorSpec{op: op, typ: typ, list: true, enum: enum}
}

func enumOp(op secpb.Operator, values ...string) operatorSpec {
	return operatorSpec{op: op, typ: _typeEnum, enum: values}
}

func findSource(source secpb.FieldSource) (sourceSpec, bool) {
	for _, s := range _sources {
		if s.source == source {
			return s, true
		}
	}

	return sourceSpec{}, false
}

func (v variant) operator(op secpb.Operator) (operatorSpec, bool) {
	for _, o := range v.ops {
		if o.op == op {
			return o, true
		}
	}

	return operatorSpec{}, false
}
