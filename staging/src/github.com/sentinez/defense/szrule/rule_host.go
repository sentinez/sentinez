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

package szrule

import (
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// HostValue is the value of a host condition as op compares it to a host
// szhttp.NormalizeHost gives: a whole host, or its end, normalized the same
// way, a part of one in lower case, a regular expression ignoring the case
// when it has upper case letters.
func HostValue(op secpb.Operator, value string) string {
	switch op {
	case secpb.Operator_OPERATOR_MATCHES:
		// lowering the pattern would change its classes, e.g. \D
		if strings.ContainsFunc(value, isUpper) {
			return "(?i)" + value
		}

		return value
	case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_NE,
		secpb.Operator_OPERATOR_SUFFIX:
		host := szhttp.NormalizeHost([]byte(value))
		if len(host) > 0 {
			return bytesconv.B2s(host)
		}
		// nothing but a port or a dot: no host is, nor ends with, it
	}

	return strings.ToLower(value)
}

func isUpper(r rune) bool { return 'A' <= r && r <= 'Z' }

// normalizeHosts is expr with the values of its host conditions as
// HostValue gives them. A copy when it has any: expr is of the setting.
func normalizeHosts(expr *secpb.Expression) *secpb.Expression {
	found := false
	eachHost(expr.GetOrCondition(), func(*secpb.Condition) { found = true })

	if !found {
		return expr
	}

	res := proto.CloneOf(expr)
	eachHost(res.GetOrCondition(), func(c *secpb.Condition) {
		c.Value = structpb.NewStringValue(HostValue(
			c.GetOperator(), c.GetValue().GetStringValue()))
	})

	return res
}

// eachHost calls fn with every host condition of groups, the nested ones
// included.
func eachHost(groups []*secpb.AndCondition, fn func(*secpb.Condition)) {
	for _, g := range groups {
		for _, r := range g.GetRules() {
			c := r.GetCondition()
			if c.GetSource() == secpb.FieldSource_FIELD_SOURCE_HOST {
				fn(c)
			}
		}

		eachHost(g.GetOrCondition(), fn)
		eachHost(g.GetAndCondition(), fn)
	}
}
