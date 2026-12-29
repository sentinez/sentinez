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

package normalize

import (
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
)

func pathCondition(key string) *secpb.Rule {
	return &secpb.Rule{Condition: &secpb.Condition{
		Source: secpb.FieldSource_FIELD_SOURCE_PATH, Key: key,
	}}
}

// unnamed a setting whose rules share a name and whose conditions share
// their content.
func unnamed() *edgepb.Setting {
	rule := func() *secpb.SecRule {
		return &secpb.SecRule{Name: "same", Expr: &secpb.Expression{
			OrCondition: []*secpb.AndCondition{{Rules: []*secpb.Rule{
				pathCondition("a"), pathCondition("a"),
			}}},
		}}
	}

	return &edgepb.Setting{
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Namespace: "shop"},
		},
		Security: &edgepb.Security{
			Secrules: []*secpb.SecRule{rule(), rule()},
			Limiters: []*secpb.RateLimit{{Name: "same"}},
		},
	}
}

func TestFillIdsAreStableAndUnique(t *testing.T) {
	a, b := unnamed(), unnamed()
	FillIds(a)
	FillIds(b)

	assert.True(t, proto.Equal(a, b), "the same setting, the same ids")
	assert.Equal(t, ResourceId("shop"), a.GetIngress().GetResource().GetId())

	ids := map[string]bool{a.GetSecurity().GetLimiters()[0].GetId(): true}
	for _, r := range a.GetSecurity().GetSecrules() {
		ids[r.GetId()] = true
		for _, c := range r.GetExpr().GetOrCondition()[0].GetRules() {
			ids[c.GetCondition().GetId()] = true
		}
	}
	assert.Len(t, ids, 7)
	assert.NotContains(t, ids, "")
}

func TestFillIdsKeepsIds(t *testing.T) {
	s := unnamed()
	FillIds(s)
	want := s.GetSecurity().GetSecrules()[0].GetId()

	// a rule of the same name put before it takes another id
	s.Security.Secrules = append(
		[]*secpb.SecRule{{Name: "same"}}, s.Security.Secrules...)
	FillIds(s)

	rules := s.GetSecurity().GetSecrules()
	assert.Equal(t, want, rules[1].GetId())
	assert.NotEqual(t, want, rules[0].GetId())
	assert.NotEqual(t, rules[2].GetId(), rules[0].GetId())
}

func TestFillIdsWithoutResource(t *testing.T) {
	assert.NotPanics(t, func() { FillIds(&edgepb.Setting{}) })
}
