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
	"github.com/sentinez/defense/szscript"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// _listOps the operators taking a list, by source: whether the request
// must equal one of its values (true) or none of them (false), as szrule
// matches them.
var _listOps = map[szscript.Source]map[secpb.Operator]bool{
	szscript.SourceIP:       {_in: true, _notIn: false},
	szscript.SourceMethod:   {_in: true, _notIn: false},
	szscript.SourceTLSGroup: {_in: true, _notIn: false},
	szscript.SourceHeader:   {_eq: true, _in: true, _ne: false, _notIn: false},
	szscript.SourceQuery:    {_eq: true, _in: true, _ne: false, _notIn: false},
}

const (
	_eq    = secpb.Operator_OPERATOR_EQ
	_ne    = secpb.Operator_OPERATOR_NE
	_in    = secpb.Operator_OPERATOR_IN
	_notIn = secpb.Operator_OPERATOR_NOT_IN
)

// listNode the node of field compared by op to the values: one of the
// values equal to it, or none of them.
func listNode(field szscript.Cond, op secpb.Operator,
	values []*structpb.Value) (szscript.Node, error) {

	oneOf, ok := _listOps[field.Source][op]
	if !ok || len(values) == 0 {
		return szscript.Node{}, unsupported("list with %s", op)
	}

	cmp := szscript.OpNe
	if oneOf {
		cmp = szscript.OpEq
	}

	nodes := make([]szscript.Node, 0, len(values))
	for _, v := range values {
		s, ok := v.GetKind().(*structpb.Value_StringValue)
		if !ok {
			return szscript.Node{}, unsupported("list value %v", v)
		}

		c := field
		c.Op, c.Value = cmp, s.StringValue
		if c.Source == szscript.SourceIP {
			// a slash: a CIDR prefix, IN ip_in, NOT_IN not ip_in
			c.Op, _ = ipOp(cmp, s.StringValue)
		}

		nodes = append(nodes, szscript.Leaf(c))
	}

	if oneOf {
		return szscript.Any(nodes...), nil
	}

	return szscript.All(nodes...), nil
}
