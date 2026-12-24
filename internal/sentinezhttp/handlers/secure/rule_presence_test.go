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

package secure

import (
	"net/http"
	"testing"

	"github.com/sentinez/defense/szrule"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

// TestRuleHeaderPresence a presence condition finds the header whatever the
// case of the name it lists.
func TestRuleHeaderPresence(t *testing.T) {
	tests := []struct {
		name     string
		giveRule *secpb.Rule
		want     bool
	}{
		{"in", cond(_header, "", _opIn, list(t, "X-API-Key")), true},
		{"in, all", cond(_header, "", _opIn,
			list(t, "x-api-key", "user-agent")), true},
		{"in, one missing", cond(_header, "", _opIn,
			list(t, "x-api-key", "x-debug")), false},
		{"eq", cond(_header, "", _opEq, str("x-api-key")), true},
		{"not in", cond(_header, "", _opNotIn, list(t, "x-api-key")), false},
		{"ne", cond(_header, "", _opNe, str("X-API-Key")), false},
		{"ne, missing", cond(_header, "", _opNe, str("x-debug")), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newTestContext(http.MethodGet, "/", "", nil)
			ctx.SetHeader([]byte("X-Api-Key"), []byte("1"))

			ev := szrule.NewEval("r", &secpb.Expression{
				OrCondition: []*secpb.AndCondition{
					{Rules: []*secpb.Rule{tt.giveRule}},
				},
			})

			assert.Equal(t, tt.want, ev(ctx, nil))
		})
	}
}
