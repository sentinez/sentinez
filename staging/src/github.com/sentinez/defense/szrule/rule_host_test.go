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
	"context"
	"testing"

	"github.com/sentinez/defense/internal/httpreq"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

type hostCase struct {
	name string
	op   secpb.Operator
	give string // value of the condition
	want bool   // on admin.x.com, however the client writes it
}

func hostCases() []hostCase {
	const (
		eq       = secpb.Operator_OPERATOR_EQ
		ne       = secpb.Operator_OPERATOR_NE
		contains = secpb.Operator_OPERATOR_CONTAINS
		prefix   = secpb.Operator_OPERATOR_PREFIX
		suffix   = secpb.Operator_OPERATOR_SUFFIX
		matches  = secpb.Operator_OPERATOR_MATCHES
	)

	return []hostCase{
		{"eq", eq, "admin.x.com", true},
		{"eq, value as a client may write it", eq, "Admin.X.com.:443", true},
		{"eq, other", eq, "www.x.com", false},
		{"ne", ne, "admin.x.com", false},
		{"ne, value in upper case", ne, "ADMIN.x.com", false},
		{"ne, other", ne, "www.x.com", true},
		{"contains", contains, "MIN.x", true},
		{"prefix", prefix, "Admin.", true},
		{"suffix", suffix, ".X.com", true},
		{"suffix, dot alone", suffix, ".", false},
		{"suffix, port alone", suffix, ":443", false},
		{"matches", matches, `^admin\.x\.com$`, true},
		{"matches, upper case", matches, `^ADMIN\.\w\.com$`, true},
		{"matches, other", matches, `^www\.`, false},
	}
}

// TestHostCondition a condition on the host sees the host the edge serves,
// not the way the client writes it.
func TestHostCondition(t *testing.T) {
	hosts := []string{
		"admin.x.com", "ADMIN.x.com", "admin.x.com:443", "admin.x.com.",
		"Admin.X.com.:8443",
	}

	for _, tt := range hostCases() {
		rule := newRule(secpb.FieldSource_FIELD_SOURCE_HOST, tt.op, tt.give)
		// in a nested group as well
		nested := &secpb.AndCondition{
			OrCondition:  []*secpb.AndCondition{groupOf(rule)},
			AndCondition: []*secpb.AndCondition{groupOf(rule)},
		}
		ev := NewEval("r", orExpr(nested))

		for _, host := range hosts {
			t.Run(tt.name+"/"+host, func(t *testing.T) {
				ctx := httpreq.NewRequestContext(context.Background(),
					&httppb.Request{Host: host})

				assert.Equal(t, tt.want, ev(ctx, nil))
			})
		}

		assert.Equal(t, tt.give,
			rule.GetCondition().GetValue().GetStringValue(),
			"the expression of the caller is left as is")
	}
}
