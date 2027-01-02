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

package szscript

import (
	"context"
	"testing"
	"time"

	"github.com/sentinez/defense/szscript/phase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slowBody an Exchange whose body comes after wait, each time it is read.
type slowBody struct {
	*fakeExchange
	wait  time.Duration
	reads int
}

func (s *slowBody) Body() []byte {
	s.reads++
	time.Sleep(s.wait)

	return s.fakeExchange.Body()
}

// TestCallSlowBody the time limit does not count the wait for the body,
// only what the script takes before and after.
//
//nolint:funlen
func TestCallSlowBody(t *testing.T) {
	const limit = 50 * time.Millisecond

	tests := []struct {
		name    string
		give    string
		wantErr string
	}{
		{"checks the body",
			`if ctx:body():find("a", 1, true) then ctx:respond(403) end`, ""},
		{"spins after the body", `ctx:body() while true do end`,
			"deadline exceeded"},
		{"reads it again and again", `while true do ctx:body() end`,
			"deadline exceeded"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Compile("t.lua", "---@stage http.request/router\n"+
				"function f(ctx) "+tt.give+" end", WithTimeout(limit))
			require.NoError(t, err)

			ex := &slowBody{fakeExchange: newFake(), wait: 2 * limit}
			responded, err := p.Call(context.Background(), phase.Request,
				"router", ex)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.LessOrEqual(t, ex.reads, 2)

				return
			}

			require.NoError(t, err)
			assert.True(t, responded)
		})
	}
}

// TestInvokeSlowBody as TestCallSlowBody, for a rule.
func TestInvokeSlowBody(t *testing.T) {
	p, err := Compile("t.lua", `function match(ctx)
		return ctx:body():find("a", 1, true) ~= nil end`,
		WithTimeout(20*time.Millisecond))
	require.NoError(t, err)

	_, err = p.Invoke(context.Background(), "match",
		&slowBody{fakeExchange: newFake(), wait: 40 * time.Millisecond})

	require.NoError(t, err)
}

// TestCallCanceled the end of the request still ends its hooks.
func TestCallCanceled(t *testing.T) {
	p, err := Compile("t.lua", `---@stage http.request/router
function f(ctx) while true do end end`, WithTimeout(time.Minute))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	_, err = p.Call(ctx, phase.Request, "router", newFake())

	require.Error(t, err)
}
