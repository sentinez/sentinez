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

package chartquery

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRollupCovers(t *testing.T) {
	path := rollup{fields: []string{"path", "status"}, measures: true}
	counts := rollup{fields: []string{"path", "status"}}
	tests := []struct {
		name string
		give *pb.ChartQuery
		roll rollup
		want bool
	}{
		{"whole", &pb.ChartQuery{Metric: _count}, path, true},
		{"group", &pb.ChartQuery{Metric: _count, GroupBy: "path"},
			path, true},
		{"another group", &pb.ChartQuery{Metric: _count,
			GroupBy: "rule_ids"}, path, false},
		{"filter", &pb.ChartQuery{Metric: _count, GroupBy: "path",
			Filters: []string{"status:500"}}, path, true},
		{"another filter", &pb.ChartQuery{Metric: _count, GroupBy: "path",
			Filters: []string{"rule_ids:r1"}}, path, false},
		{"distinct", &pb.ChartQuery{Metric: _distinct, Field: "path"},
			counts, true},
		{"measure", &pb.ChartQuery{Metric: _sum, Field: "latency"},
			path, true},
		{"no measure", &pb.ChartQuery{Metric: _sum, Field: "latency"},
			counts, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.roll.covers(statementOf(t, tt.give)))
		})
	}
}

// the views of every chart of a minute or more are made of whole buckets.
func TestLevelsHoldIntervals(t *testing.T) {
	known := histogram.Intervals()
	for _, l := range _levels {
		assert.True(t, slices.ContainsFunc(known,
			func(i histogram.Interval) bool {
				return i.Interval == l.Interval && i.Bucket == l.Bucket
			}), l.Bucket)
	}

	for _, i := range known {
		held := slices.ContainsFunc(_levels,
			func(l histogram.Interval) bool { return i.Bucket%l.Bucket == 0 })

		assert.Equal(t, i.Bucket >= time.Minute, held, i.Bucket)
	}
}

func TestViewDef(t *testing.T) {
	got, err := _testSpec.viewDef(Rollup{Name: "path",
		Fields: []string{"path", "rule_ids"}})

	require.NoError(t, err)
	assert.Equal(t, "by.path", got.Name)
	assert.Equal(t, []string{"path", "rule_ids"}, got.GroupBy)
	assert.Equal(t, []es.Part{
		{Fn: es.Sum, Expr: "latency", As: "latency_sum"},
		{Fn: es.Count, Expr: "latency", As: "latency_count"},
		{Fn: es.Min, Expr: "latency", As: "latency_min"},
		{Fn: es.Max, Expr: "latency", As: "latency_max"},
		{Fn: es.Sum, As: "latency_le_10",
			Expr: "CASE WHEN (latency) <= 10 THEN 1 ELSE 0 END"},
		{Fn: es.Sum, As: "latency_le_100",
			Expr: "CASE WHEN (latency) <= 100 THEN 1 ELSE 0 END"},
	}, got.Parts)
}

func TestViewDefRejects(t *testing.T) {
	spec := Spec{Columns: eventsql.Columns{Fields: []eventsql.Field{
		eventsql.Expression("type", dbx.Text, "action->>'type'")}}}

	for _, name := range []string{"none", "type"} {
		_, err := spec.viewDef(Rollup{Fields: []string{name}})

		assert.Error(t, err, name)
	}
}

// viewsOf a es.Source whose every view is views.
type viewsOf struct {
	es.Source
	views es.Views
}

func (v viewsOf) OpenViews(context.Context, es.ViewDef,
	[]histogram.Interval) (es.Views, error) {
	return v.views, nil
}

// TestOpenRollupsCounts: a chart reads the Counts before a Rollup of the same
// field, but for a measure or the key of the histogram, which they lack.
func TestOpenRollupsCounts(t *testing.T) {
	spec := Spec{
		Key:     "status",
		Counts:  []Counts{{Fields: []string{"path"}}},
		Rollups: []Rollup{{Name: "path", Fields: []string{"path"}}},
		Columns: eventsql.Columns{Fields: []eventsql.Field{
			eventsql.Column("path"),
			eventsql.TypedColumn("status", dbx.Int4),
		}},
	}
	rollups, err := spec.openRollups(t.Context(), viewsOf{})
	require.NoError(t, err)
	require.Len(t, rollups, 3)

	tests := []struct {
		name string
		give *pb.ChartQuery
		want int
	}{
		{"count", &pb.ChartQuery{Metric: _count, GroupBy: "path"}, 1},
		{"distinct", &pb.ChartQuery{Metric: _distinct, Field: "path"}, 1},
		{"key", &pb.ChartQuery{Metric: _count, GroupBy: "path",
			Filters: []string{"status:500"}}, 2},
		{"measure", &pb.ChartQuery{Metric: _sum, Field: "latency",
			GroupBy: "path"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := statementOf(t, tt.give)

			assert.Equal(t, tt.want, slices.IndexFunc(rollups,
				func(r rollup) bool { return r.covers(st) }))
		})
	}
}
