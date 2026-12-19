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

package szprotobuf

import (
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// withField m with the field num of a newer schema, set to v.
func withField(m proto.Message, num protowire.Number, v uint64) {
	raw := protowire.AppendTag(nil, num, protowire.VarintType)
	raw = protowire.AppendVarint(raw, v)

	r := m.ProtoReflect()
	r.SetUnknown(append(r.GetUnknown(), raw...))
}

// expr an expression whose second rule tests operator.
func expr(operator secpb.Operator) *secpb.Expression {
	return &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		Rules: []*secpb.Rule{
			{Condition: &secpb.Condition{}},
			{Condition: &secpb.Condition{Operator: operator}},
		},
	}}}
}

func TestUnknownNone(t *testing.T) {
	assert.Nil(t, Unknown(expr(secpb.Operator_OPERATOR_EQ)))
	assert.Nil(t, Unknown(nil))
}

func TestUnknownField(t *testing.T) {
	e := expr(secpb.Operator_OPERATOR_EQ)
	withField(e, 90, 1)
	withField(e.OrCondition[0].Rules[1], 91, 1)
	withField(e.OrCondition[0].Rules[1], 91, 2)

	assert.Equal(t, []string{
		"or_condition[0].rules[1]: field 91",
		"field 90",
	}, Unknown(e))
}

func TestUnknownEnumValue(t *testing.T) {
	assert.Equal(t,
		[]string{"or_condition[0].rules[1].condition.operator: enum value 999"},
		Unknown(expr(secpb.Operator(999))))
}

func TestUnknownSurvivesBinaryDecoding(t *testing.T) {
	e := expr(secpb.Operator_OPERATOR_EQ)
	withField(e, 90, 1)
	raw, err := proto.Marshal(e)
	require.NoError(t, err)

	var got secpb.Expression
	require.NoError(t, proto.Unmarshal(raw, &got))

	assert.Equal(t, []string{"field 90"}, Unknown(&got))
}

func TestUnknownInMapValue(t *testing.T) {
	s, err := structpb.NewStruct(map[string]any{"k": "v"})
	require.NoError(t, err)
	value := s.GetFields()["k"]
	require.NotNil(t, value)
	withField(value, 90, 1)

	assert.Equal(t, []string{`fields["k"]: field 90`}, Unknown(s))
}
