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

// Package actionparam reads the params of the rule actions
// (rule.v1.SecurityAction, rule.v1.TrafficAction).
package actionparam

import (
	"strconv"

	"google.golang.org/protobuf/types/known/structpb"
)

// String the param key of params, formatted by Value; empty when missing.
func String(params *structpb.Struct, key string) string {
	return Value(params.GetFields()[key])
}

// Value formats a param value: YAML numbers and booleans arrive as such,
// not as strings. Lists, maps and null are empty.
func Value(v *structpb.Value) string {
	switch k := v.GetKind().(type) {
	case *structpb.Value_StringValue:
		return k.StringValue
	case *structpb.Value_NumberValue:
		return strconv.FormatFloat(k.NumberValue, 'f', -1, 64)
	case *structpb.Value_BoolValue:
		return strconv.FormatBool(k.BoolValue)
	default:
		return ""
	}
}
