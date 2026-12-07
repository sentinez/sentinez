// Copyright 2025 Duc-Hung Ho.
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

package memory

import (
	"errors"
	"testing"

	"github.com/sentinez/scripting"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/memory/scripts"
	"github.com/sentinez/sentinez/internal/memory/secratelimits"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadRateLimiterKeepsAllLimiters(t *testing.T) {
	m := &MemStore{limiter: secratelimits.New()}
	err := m.LoadRateLimiter(&edgepb.Setting{
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Domain: "multi-limiter"},
		},
		Security: &edgepb.Security{Limiters: []*edgepb.RateLimit{
			newRateLimit("a", typepb.Status_STATUS_ACTIVE, 1),
			newRateLimit("b", typepb.Status_STATUS_DISABLE, 1),
			newRateLimit("c", typepb.Status_STATUS_ACTIVE, 2),
		}},
	})
	if err != nil {
		t.Fatalf("LoadRateLimiter: %v", err)
	}

	entries := m.Limiter().Load("multi-limiter")
	if len(entries) != 2 {
		t.Fatalf("limiters = %d, want 2", len(entries))
	}

	var got []string
	for _, e := range entries {
		got = append(got, e.Rule.GetId())
	}

	if len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("limiters = %v, want [a c]", got)
	}

	if entries[0].Limiter == entries[1].Limiter {
		t.Error("limiters share the same RateLimiter")
	}
}

func TestLoadRateLimiterKeepsCounters(t *testing.T) {
	m := &MemStore{limiter: secratelimits.New()}
	load := func(limits ...*edgepb.RateLimit) []secratelimits.Entry {
		t.Helper()
		err := m.LoadRateLimiter(&edgepb.Setting{
			Ingress: &edgepb.Ingress{
				Resource: &edgepb.Resource{Domain: "reload-limiter"},
			},
			Security: &edgepb.Security{Limiters: limits},
		})
		require.NoError(t, err)

		return m.Limiter().Load("reload-limiter")
	}

	first := load(newRateLimit("a", typepb.Status_STATUS_ACTIVE, 1))
	require.Len(t, first, 1)
	require.True(t, first[0].Limiter.Allow("1.1.1.1"))
	require.False(t, first[0].Limiter.Allow("1.1.1.1"))

	same := load(newRateLimit("a", typepb.Status_STATUS_ACTIVE, 1))
	require.Len(t, same, 1)
	assert.Same(t, first[0].Limiter, same[0].Limiter)
	assert.False(t, same[0].Limiter.Allow("1.1.1.1"))

	changed := load(newRateLimit("a", typepb.Status_STATUS_ACTIVE, 2))
	require.Len(t, changed, 1)
	assert.NotSame(t, first[0].Limiter, changed[0].Limiter)
}

func TestLoadRateLimiterRequiresExpr(t *testing.T) {
	m := &MemStore{limiter: secratelimits.New()}
	err := m.LoadRateLimiter(&edgepb.Setting{
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Domain: "no-expr-limiter"},
		},
		Security: &edgepb.Security{Limiters: []*edgepb.RateLimit{{
			Ingress: &secrulepb.SecRule{
				Id: "a", Status: typepb.Status_STATUS_ACTIVE,
			},
			TimeWindow: "1s",
			Timeout:    "1s",
		}}},
	})

	if !errors.Is(err, errLimiterNoExpr) {
		t.Fatalf("LoadRateLimiter: %v, want %v", err, errLimiterNoExpr)
	}
}

func newRateLimit(
	id string, status typepb.Status, limit int64,
) *edgepb.RateLimit {
	expr := &rulepb.Expression{
		OrCondition: []*rulepb.AndCondition{{}},
	}

	return &edgepb.RateLimit{
		Ingress: &secrulepb.SecRule{
			Id: id, Status: status, Expr: expr,
		},
		TimeWindow:  "1s",
		Timeout:     "1s",
		MaxRequests: limit,
	}
}

const _keySrc = `function key(ctx)
  if ctx:path() == "/login" then return true end
end`

type limiterScriptTest struct {
	name    string
	give    *secrulepb.SecRule
	wantErr error
}

func limiterScriptTests() []limiterScriptTest {
	return []limiterScriptTest{
		{"script", &secrulepb.SecRule{Script: _keySrc}, nil},
		{"not declarative", &secrulepb.SecRule{
			Script: `function key(ctx) return ctx:header("K") end`,
		}, scripting.ErrNotDeclarative},
		{"both", &secrulepb.SecRule{
			Script: _keySrc,
			Expr: &rulepb.Expression{
				OrCondition: []*rulepb.AndCondition{{}},
			},
		}, scripts.ErrExprAndScript},
		{"neither", &secrulepb.SecRule{}, errLimiterNoExpr},
	}
}

func TestLoadRateLimiterScript(t *testing.T) {
	tests := limiterScriptTests()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.give.Status = typepb.Status_STATUS_ACTIVE
			m := &MemStore{limiter: secratelimits.New()}

			err := m.LoadRateLimiter(&edgepb.Setting{
				Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
					Domain: "script-" + tt.name,
				}},
				Security: &edgepb.Security{Limiters: []*edgepb.RateLimit{{
					Ingress: tt.give, TimeWindow: "1s", Timeout: "1s",
				}}},
			})

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("LoadRateLimiter: %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadRateLimiterScriptNoKey(t *testing.T) {
	m := &MemStore{limiter: secratelimits.New()}
	err := m.LoadRateLimiter(&edgepb.Setting{
		Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Domain: "script-nokey"},
		},
		Security: &edgepb.Security{Limiters: []*edgepb.RateLimit{{
			Ingress: &secrulepb.SecRule{
				Status: typepb.Status_STATUS_ACTIVE,
				Script: `function match(ctx) end`,
			},
			TimeWindow: "1s", Timeout: "1s",
		}}},
	})

	if err == nil {
		t.Fatal("LoadRateLimiter: want an error for a script without key")
	}
}
