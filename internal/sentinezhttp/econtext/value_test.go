// Copyright 2026 Sentinéz Labs.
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

package econtext_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
)

func TestCutValue(t *testing.T) {
	whole := strings.Repeat("a", econtext.MaxValueBytes)
	tests := []struct {
		name string
		give string
		want string
	}{
		{name: "empty"},
		{name: "at the limit", give: whole, want: whole},
		{name: "over", give: whole + "b", want: whole + "[truncated]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, econtext.CutValue(tt.give))
		})
	}
}

// TestRuleRequestOf_Bounded a long URL does not make a rule event, which
// holds it twice, too large to be exported.
func TestRuleRequestOf_Bounded(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://a.example.com/", nil)
	req.URL.RawQuery = "q=" + strings.Repeat("a", 1<<20)
	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})

	got := econtext.RuleRequestOf(ctx)

	const want = econtext.MaxValueBytes + len(econtext.CutMark)
	assert.Len(t, got.Path, want)
	assert.Len(t, got.Query, want)
}
