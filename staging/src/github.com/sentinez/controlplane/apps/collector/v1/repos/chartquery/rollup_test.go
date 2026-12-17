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
	"slices"
	"testing"
	"time"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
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
	assert.Equal(t, []timescale.Aggregate{
		{Fn: timescale.Sum, Expr: "latency", As: "latency_sum"},
		{Fn: timescale.Count, Expr: "latency", As: "latency_count"},
		{Fn: timescale.Min, Expr: "latency", As: "latency_min"},
		{Fn: timescale.Max, Expr: "latency", As: "latency_max"},
		{Fn: timescale.Sum, As: "latency_le_10",
			Expr: "CASE WHEN (latency) <= 10 THEN 1 ELSE 0 END"},
		{Fn: timescale.Sum, As: "latency_le_100",
			Expr: "CASE WHEN (latency) <= 100 THEN 1 ELSE 0 END"},
	}, got.Aggregates)
}

func TestViewDefRejects(t *testing.T) {
	spec := Spec{Columns: eventsql.Columns{Fields: []eventsql.Field{
		eventsql.Expression("type", dbx.Text, "action->>'type'")}}}

	for _, name := range []string{"none", "type"} {
		_, err := spec.viewDef(Rollup{Fields: []string{name}})

		assert.Error(t, err, name)
	}
}
