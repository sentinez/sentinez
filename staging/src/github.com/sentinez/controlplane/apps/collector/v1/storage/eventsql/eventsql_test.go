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

package eventsql

import (
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _cols = Columns{
	RequestId:   "request_id",
	ResourceId:  "resource_id",
	TenantId:    "tenant_id",
	MatchedTime: "matched_time",
	Fields: []Field{
		TypedColumn("status", dbx.Int4),
		TypedColumn("rule_ids", dbx.TextArr),
		TypedColumn("rule_nums", dbx.IntArr),
		Expression("action", dbx.Text, "action->>'type'"),
	},
	Dialect: tsstore.Dialect{},
}

var (
	_applyFrom = time.UnixMilli(1000)
	_applyTo   = time.UnixMilli(2000)
)

var _applyCases = []struct {
	name     string
	give     *eventfilter.Filter
	wantSQL  string
	wantArgs []any
}{
	{
		name:    "nil",
		wantSQL: "SELECT id FROM t ORDER BY matched_time DESC",
	},
	{
		name: "every field",
		give: &eventfilter.Filter{
			RequestIds:  []string{"req_1"},
			ResourceIds: []string{"r1", "r2"},
			From:        _applyFrom,
			To:          _applyTo,
			Page:        &typepb.Pages{Size: 10, Index: 3},
		},
		wantSQL: "SELECT id FROM t WHERE request_id IN (?) " +
			"AND resource_id IN (?,?) " +
			"AND matched_time >= ? AND matched_time < ? " +
			"ORDER BY matched_time DESC LIMIT 10 OFFSET 20",
		wantArgs: []any{"req_1", "r1", "r2", int64(1000), int64(2000)},
	},
	{
		name:    "page without index",
		give:    &eventfilter.Filter{Page: &typepb.Pages{Size: 10}},
		wantSQL: "SELECT id FROM t ORDER BY matched_time DESC",
	},
}

func TestApply(t *testing.T) {
	for _, tt := range _applyCases {
		t.Run(tt.name, func(t *testing.T) {
			b, err := Apply(sq.Select("id").From("t"), tt.give, _cols)
			require.NoError(t, err)

			gotSQL, gotArgs, err := b.ToSql()
			require.NoError(t, err)
			assert.Equal(t, tt.wantSQL, gotSQL)
			assert.Equal(t, tt.wantArgs, gotArgs)
		})
	}
}

func TestWhereSkipsOrderAndPage(t *testing.T) {
	give := &eventfilter.Filter{
		ResourceIds: []string{"r1"},
		From:        time.UnixMilli(1000),
		Page:        &typepb.Pages{Size: 10, Index: 3},
	}

	b, err := Where(sq.Select("id").From("t"), give, _cols)
	require.NoError(t, err)

	gotSQL, gotArgs, err := b.ToSql()
	require.NoError(t, err)
	assert.Equal(t,
		"SELECT id FROM t WHERE resource_id IN (?) AND matched_time >= ?",
		gotSQL)
	assert.Equal(t, []any{"r1", int64(1000)}, gotArgs)
}

func TestWhereMatches(t *testing.T) {
	give := &eventfilter.Filter{Matches: []eventfilter.Match{
		{Field: "status", Value: "429"},
		{Field: "rule_ids", Value: "941100"},
		{Field: "rule_nums", Value: "7"},
		{Field: "action", Value: "8"},
	}}

	b, err := Where(sq.Select("id").From("t"), give, _cols)
	require.NoError(t, err)

	gotSQL, gotArgs, err := b.ToSql()
	require.NoError(t, err)
	assert.Equal(t, "SELECT id FROM t WHERE (status) = ? "+
		"AND ? = ANY(rule_ids) AND ? = ANY(rule_nums) "+
		"AND (action->>'type') = ?", gotSQL)
	assert.Equal(t, []any{int32(429), "941100", int32(7), "8"}, gotArgs)
}

// _action the expression of the action field of _cols.
const _action = "(action->>'type')"

var _operatorCases = []struct {
	give     eventfilter.Match
	wantCond string
	wantArg  any
}{
	{eventfilter.Match{Field: "status", Op: eventfilter.OpNe, Value: "4"},
		"COALESCE(NOT ((status) = ?), TRUE)", int32(4)},
	{eventfilter.Match{Field: "rule_ids", Op: eventfilter.OpNe, Value: "a"},
		"COALESCE(NOT (? = ANY(rule_ids)), TRUE)", "a"},
	{eventfilter.Match{Field: "status", Op: eventfilter.OpGte, Value: "4"},
		"(status) >= ?", int32(4)},
	{eventfilter.Match{Field: "status", Op: eventfilter.OpLte, Value: "4"},
		"(status) <= ?", int32(4)},
	{eventfilter.Match{Field: "action", Op: eventfilter.OpContains,
		Value: `A_%\`}, "LOWER(" + _action + "::TEXT) LIKE ?",
		`%a\_\%\\%`},
	{eventfilter.Match{Field: "action", Op: eventfilter.OpPrefix,
		Value: "/Api"}, "LOWER(" + _action + "::TEXT) LIKE ?", "/api%"},
	{eventfilter.Match{Field: "action", Op: eventfilter.OpCIDR,
		Value: "192.168.1.7/24"}, tsstore.Dialect{}.InNetwork(
		_action+"::TEXT", "?"), "192.168.1.0/24"},
	{eventfilter.Match{Field: "action", Op: eventfilter.OpCIDR,
		Value: "::1"}, tsstore.Dialect{}.InNetwork(
		_action+"::TEXT", "?"), "::1/128"},
}

func TestWhereOperators(t *testing.T) {
	for _, tt := range _operatorCases {
		t.Run(tt.give.Field+" "+string(tt.give.Op), func(t *testing.T) {
			b, err := Where(sq.Select("id").From("t"), &eventfilter.Filter{
				Matches: []eventfilter.Match{tt.give}}, _cols)
			require.NoError(t, err)

			gotSQL, gotArgs, err := b.ToSql()
			require.NoError(t, err)
			assert.Equal(t, "SELECT id FROM t WHERE "+tt.wantCond, gotSQL)
			assert.Equal(t, []any{tt.wantArg}, gotArgs)
		})
	}
}

func TestWhereRejectsOperator(t *testing.T) {
	tests := []struct {
		give    eventfilter.Match
		wantErr error
	}{
		{eventfilter.Match{Field: "status", Op: eventfilter.OpContains,
			Value: "4"}, eventfilter.ErrInvalidFilter},
		{eventfilter.Match{Field: "action", Op: eventfilter.OpGte,
			Value: "4"}, eventfilter.ErrInvalidFilter},
		{eventfilter.Match{Field: "rule_ids", Op: eventfilter.OpPrefix,
			Value: "a"}, eventfilter.ErrInvalidFilter},
		{eventfilter.Match{Field: "action", Op: eventfilter.OpCIDR,
			Value: "10.0.0.0/99"}, eventfilter.ErrInvalidValue},
	}

	for _, tt := range tests {
		t.Run(tt.give.Field+" "+string(tt.give.Op), func(t *testing.T) {
			_, err := Where(sq.Select("id").From("t"), &eventfilter.Filter{
				Matches: []eventfilter.Match{tt.give}}, _cols)

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestMatchValue(t *testing.T) {
	tests := []struct {
		name string
		give Field
		want any
	}{
		{"text", Column("c"), "12"},
		{"int4", TypedColumn("c", dbx.Int4), int32(12)},
		{"int4 array", TypedColumn("c", dbx.IntArr), int32(12)},
		{"int8", TypedColumn("c", dbx.Int8), int64(12)},
		{"text array", TypedColumn("c", dbx.TextArr), "12"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match := eventfilter.Match{Field: "c", Value: "12"}

			got, err := match.ValueOf(tt.give.Field)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWhereRejectsValue(t *testing.T) {
	tests := []struct {
		name string
		give eventfilter.Match
	}{
		{"not a number", eventfilter.Match{Field: "status", Value: "abc"}},
		{"overflow", eventfilter.Match{Field: "status", Value: "99999999999"}},
		{"array element", eventfilter.Match{Field: "rule_nums", Value: "x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			give := &eventfilter.Filter{Matches: []eventfilter.Match{tt.give}}

			_, err := Where(sq.Select("id").From("t"), give, _cols)

			assert.ErrorIs(t, err, eventfilter.ErrInvalidValue)
		})
	}
}

func TestCond(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		got, err := Cond(nil, _cols)

		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("empty", func(t *testing.T) {
		got, err := Cond(&eventfilter.Filter{}, _cols)

		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("conditions", func(t *testing.T) {
		give := &eventfilter.Filter{
			RequestIds: []string{"req_1"},
			From:       time.UnixMilli(1000),
		}

		cond, err := Cond(give, _cols)
		require.NoError(t, err)

		gotSQL, gotArgs, err := cond.ToSql()
		require.NoError(t, err)
		assert.Equal(t, "(request_id IN (?) AND matched_time >= ?)", gotSQL)
		assert.Equal(t, []any{"req_1", int64(1000)}, gotArgs)
	})
}

func TestCondInvalid(t *testing.T) {
	give := &eventfilter.Filter{Matches: []eventfilter.Match{
		{Field: "status", Value: "x"}}}

	_, err := Cond(give, _cols)

	assert.ErrorIs(t, err, eventfilter.ErrInvalidValue)
}

func TestWhereRejectsUnknownField(t *testing.T) {
	give := &eventfilter.Filter{Matches: []eventfilter.Match{
		{Field: "headers", Value: "x"}}}

	_, err := Where(sq.Select("id").From("t"), give, _cols)

	assert.ErrorIs(t, err, eventfilter.ErrUnknownField)
}

func TestWhereTenants(t *testing.T) {
	give := &eventfilter.Filter{TenantIds: []string{"tnt_1", "tnt_2"}}

	b, err := Where(sq.Select("id").From("t"), give, _cols)
	require.NoError(t, err)

	gotSQL, gotArgs, err := b.ToSql()
	require.NoError(t, err)
	assert.Equal(t, "SELECT id FROM t WHERE tenant_id IN (?,?)", gotSQL)
	assert.Equal(t, []any{"tnt_1", "tnt_2"}, gotArgs)
}

func TestWhereTenantsWithoutColumn(t *testing.T) {
	give := &eventfilter.Filter{TenantIds: []string{"tnt_1"}}
	cols := _cols
	cols.TenantId = ""

	_, err := Where(sq.Select("id").From("t"), give, cols)
	require.ErrorIs(t, err, eventfilter.ErrUnknownField)
}
