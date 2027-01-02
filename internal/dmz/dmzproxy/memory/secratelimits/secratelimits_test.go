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

package secratelimits

import (
	"testing"
	"time"

	"github.com/sentinez/defense/szscript"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/scripts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_active = typepb.Status_STATUS_ACTIVE
	_client = "192.0.2.1"
)

// ignore an OnBlock for the tests that do not look at it.
func ignore(string, time.Time) {}

func TestBuildKeepsAllLimiters(t *testing.T) {
	entries, err := Build(nil, []*secpb.RateLimit{
		newRateLimit("a", _active, 1),
		newRateLimit("b", typepb.Status_STATUS_DISABLE, 1),
		newRateLimit("c", _active, 2),
	}, ignore)

	require.NoError(t, err)
	require.Equal(t, []string{"a", "c"}, idsOf(entries))
	assert.NotSame(t, entries[0].Limiter, entries[1].Limiter)
}

func TestBuildOrdersByPriority(t *testing.T) {
	low, high := newRateLimit("low", _active, 1),
		newRateLimit("high", _active, 1)
	high.Priority = 9

	entries, err := Build(nil, []*secpb.RateLimit{low, high}, ignore)

	require.NoError(t, err)
	assert.Equal(t, []string{"high", "low"}, idsOf(entries))
}

func TestBuildKeepsCounters(t *testing.T) {
	var prev []Entry
	load := func(limits ...*secpb.RateLimit) Entry {
		t.Helper()
		entries, err := Build(prev, limits, ignore)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		prev = entries

		return entries[0]
	}

	first := load(newRateLimit("a", _active, 1))
	require.True(t, first.Limiter.Allow("1.1.1.1"))
	require.False(t, first.Limiter.Allow("1.1.1.1"))

	same := load(newRateLimit("a", _active, 1))
	assert.Same(t, first.Limiter, same.Limiter)
	assert.False(t, same.Limiter.Allow("1.1.1.1"))

	changed := load(newRateLimit("a", _active, 2))
	assert.NotSame(t, first.Limiter, changed.Limiter)
}

const _keySrc = `function key(ctx)
  if ctx:path() == "/login" then return true end
end`

// TestBuildChecksWhatALimiterCounts a limiter says it by an expr or by a
// script, one of them, disabled or not.
func TestBuildChecksWhatALimiterCounts(t *testing.T) {
	all := &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}}
	tests := []struct {
		name       string
		giveScript string
		giveExpr   *secpb.Expression
		wantErr    error
	}{
		{"expr", "", all, nil},
		{"script", _keySrc, nil, nil},
		{"not declarative",
			`function key(ctx) return ctx:header("K") end`, nil,
			szscript.ErrNotDeclarative},
		{"both", _keySrc, all, scripts.ErrExprAndScript},
		{"neither", "", nil, errNoExpr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Build(nil, []*secpb.RateLimit{{
				Script: tt.giveScript, Expr: tt.giveExpr, Status: _active,
				TimeWindow: "1s", Timeout: "1s",
			}}, ignore)

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestBuildRejectsADisabledLimiterWithoutExpr(t *testing.T) {
	_, err := Build(nil, []*secpb.RateLimit{{Id: "a"}}, ignore)

	require.ErrorIs(t, err, errNoExpr)
}

func TestBuildScriptNoKey(t *testing.T) {
	_, err := Build(nil, []*secpb.RateLimit{{
		Status:     _active,
		Script:     `function match(ctx) end`,
		TimeWindow: "1s", Timeout: "1s",
	}}, ignore)

	require.Error(t, err, "a script without key")
}

// TestBuildTellsTheBlockedClients only a limiter of every request tells the
// clients it blocks: the TLS handshake knows nothing of the others.
func TestBuildTellsTheBlockedClients(t *testing.T) {
	tests := []struct {
		name string
		give *secpb.RateLimit
		want []string
	}{
		{"every request", newRateLimit("a", _active, 1), []string{_client}},
		{"a path", loginRateLimit("a", 1), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var blocked []string
			entries, err := Build(nil, []*secpb.RateLimit{tt.give},
				func(client string, _ time.Time) {
					blocked = append(blocked, client)
				})
			require.NoError(t, err)
			require.Len(t, entries, 1)

			require.True(t, entries[0].Limiter.Allow(_client))
			require.False(t, entries[0].Limiter.Allow(_client))

			assert.Equal(t, tt.want, blocked)
			assert.Equal(t, tt.want != nil, entries[0].Transport)
		})
	}
}

func idsOf(entries []Entry) []string {
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.Rule.GetId())
	}

	return ids
}

func newRateLimit(
	id string, status typepb.Status, limit int64,
) *secpb.RateLimit {
	expr := &secpb.Expression{
		OrCondition: []*secpb.AndCondition{{}},
	}

	return &secpb.RateLimit{
		Id: id, Status: status, Expr: expr,
		TimeWindow:  "1s",
		Timeout:     "1s",
		MaxRequests: limit,
	}
}

// loginRateLimit newRateLimit of the requests of /login only.
func loginRateLimit(id string, limit int64) *secpb.RateLimit {
	l := newRateLimit(id, _active, limit)
	l.Expr = &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		Rules: []*secpb.Rule{{Condition: &secpb.Condition{
			Source:   secpb.FieldSource_FIELD_SOURCE_PATH,
			Operator: secpb.Operator_OPERATOR_PREFIX,
			Value:    structpb.NewStringValue("/login"),
		}}},
	}}}

	return l
}
