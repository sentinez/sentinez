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

type ipCase struct {
	name   string
	give   string // value of the condition
	giveIP string // client
	want   bool
}

func ipCases() []ipCase {
	return []ipCase{
		{name: "address", give: "1.2.3.4", giveIP: "1.2.3.4", want: true},
		{name: "other", give: "1.2.3.4", giveIP: "1.2.3.40"},
		{name: "prefix", give: "1.2.3.9/24", giveIP: "1.2.3.4", want: true},
		{name: "ipv6 upper case", give: "2001:DB8::1",
			giveIP: "2001:db8::1", want: true},
		{name: "ipv6 not shortened", give: "2001:db8:0::1",
			giveIP: "2001:db8::1", want: true},
		{name: "ipv6 other", give: "2001:DB8::2", giveIP: "2001:db8::1"},
		{name: "mapped prefix", give: "::ffff:1.2.3.0/120",
			giveIP: "1.2.3.4", want: true},
		{name: "mapped address", give: "::ffff:1.2.3.4",
			giveIP: "1.2.3.4", want: true},
		{name: "mapped client, address", give: "1.2.3.4",
			giveIP: "::ffff:1.2.3.4", want: true},
		{name: "mapped client, prefix", give: "1.2.3.0/24",
			giveIP: "::ffff:1.2.3.4", want: true},
		{name: "short mapped prefix", give: "::ffff:0:0/80",
			giveIP: "1.2.3.4"},
		{name: "ipv4 on ipv6", give: "0.0.0.0/0", giveIP: "2001:db8::1"},
		{name: "no client", give: "0.0.0.0/0", giveIP: ""},
	}
}

// TestIPCondition an address matches however it is written, by each
// operator.
func TestIPCondition(t *testing.T) {
	const ip = secpb.FieldSource_FIELD_SOURCE_IP

	for _, tt := range ipCases() {
		list := []string{"192.0.2.1", tt.give}
		rules := map[*secpb.Rule]bool{
			newRule(ip, secpb.Operator_OPERATOR_EQ, tt.give): tt.want,
			newRule(ip, secpb.Operator_OPERATOR_NE, tt.give): !tt.want,
			newRule(ip, secpb.Operator_OPERATOR_IN, list):    tt.want,
			newRule(ip, _notIn, list):                        !tt.want,
		}

		for rule, want := range rules {
			op := rule.GetCondition().GetOperator().String()
			t.Run(tt.name+"/"+op, func(t *testing.T) {
				ctx := httpreq.NewRequestContext(context.Background(),
					&httppb.Request{ClientIp: tt.giveIP})

				assert.Equal(t, want,
					NewEval("r", orExpr(groupOf(rule)))(ctx, nil))
			})
		}
	}
}

func TestIPConditionAllocs(t *testing.T) {
	src := []byte("2001:db8::1")

	allocs := testing.AllocsPerRun(100, func() {
		client := clientIP(src)
		_ = matchIP(client, "10.0.0.0/8") || matchIP(client, "2001:DB8::1")
	})

	assert.Zero(t, allocs)
}
