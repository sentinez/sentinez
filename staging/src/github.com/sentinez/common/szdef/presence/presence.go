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

// Package presence tells the presence conditions written before only the
// empty key meant one.
package presence

import (
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// _legacyKeys the key that meant no key in a condition on the headers or
// on the query: the presence of the fields its value names.
var _legacyKeys = map[secpb.FieldSource]string{
	secpb.FieldSource_FIELD_SOURCE_HEADER: "header",
	secpb.FieldSource_FIELD_SOURCE_QUERY:  "query",
}

// IsLegacy reports whether cond is a presence condition written with the
// key "header" or "query" instead of none. The rules read any key as the
// name of a field, so normalize.NormalizeEdgeSetting drops this one. An
// operator a presence condition never took compares the value of the field
// named so.
func IsLegacy(cond *secpb.Condition) bool {
	key := cond.GetKey()
	if key == "" || key != _legacyKeys[cond.GetSource()] {
		return false
	}

	switch cond.GetOperator() {
	case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_NE,
		secpb.Operator_OPERATOR_IN, secpb.Operator_OPERATOR_NOT_IN:
		return true
	}

	return false
}
