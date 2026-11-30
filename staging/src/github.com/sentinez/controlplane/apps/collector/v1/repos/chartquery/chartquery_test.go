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
	"testing"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_count    = pb.ChartMetric_CHART_METRIC_COUNT
	_distinct = pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT
	_sum      = pb.ChartMetric_CHART_METRIC_SUM
	_p95      = pb.ChartMetric_CHART_METRIC_P95
)

var _testSpec = Spec{
	Columns: eventsql.Columns{Fields: []eventsql.Field{
		eventsql.Column("path"),
		eventsql.TypedColumn("status", dbx.Int4),
		eventsql.TypedColumn("rule_ids", dbx.TextArr),
	}},
	Measures: []Measure{{
		Field: eventsql.TypedColumn("latency", dbx.Int8),
		Unit:  pb.ChartUnit_CHART_UNIT_MICROSECONDS,
	}},
	Key: "status",
}

func TestStatementAggregate(t *testing.T) {
	tests := []struct {
		name string
		give *pb.ChartQuery
		want string
	}{
		{"count", &pb.ChartQuery{Metric: _count}, "count(*)"},
		{
			"distinct",
			&pb.ChartQuery{Metric: _distinct, Field: "path"},
			"count(DISTINCT (path))",
		},
		{
			"sum",
			&pb.ChartQuery{Metric: _sum, Field: "latency"}, "sum(latency)",
		},
		{
			"p95",
			&pb.ChartQuery{Metric: _p95, Field: "latency"},
			"percentile_cont(0.95) WITHIN GROUP (ORDER BY latency)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, statementOf(t, tt.give).agg)
		})
	}
}

// every plan of the catalog must have a statement: the metrics package
// chart lets through are those this one knows.
func TestStatementOfEveryMetric(t *testing.T) {
	for n := range pb.ChartMetric_name {
		metric := pb.ChartMetric(n)
		for _, field := range []string{"", "path", "latency"} {
			p, err := _testSpec.catalog().Plan(
				&pb.ChartQuery{Metric: metric, Field: field})
			if err != nil {
				continue
			}

			_, err = _testSpec.statement(p)
			assert.NoError(t, err, "%s of %q", metric, field)
		}
	}
}

// the names of a plan are never written in the SQL.
func TestStatementLooksNamesUp(t *testing.T) {
	const evil = "path); DROP TABLE t; --"

	tests := []struct {
		name string
		give *chart.Plan
	}{
		{"distinct", &chart.Plan{Metric: _distinct, Field: evil}},
		{"measure", &chart.Plan{Metric: _sum, Field: evil}},
		{"group", &chart.Plan{Metric: _count, GroupBy: evil}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := _testSpec.statement(tt.give)

			assert.Error(t, err)
		})
	}
}

func statementOf(t *testing.T, q *pb.ChartQuery) *statement {
	t.Helper()

	p, err := _testSpec.catalog().Plan(q)
	require.NoError(t, err)

	st, err := _testSpec.statement(p)
	require.NoError(t, err)

	return st
}

func TestTopQuery(t *testing.T) {
	p := statementOf(t, &pb.ChartQuery{
		Metric: _p95, Field: "latency", GroupBy: "path", Limit: 3})

	sql, _, err := topQuery(sq.Select().From("t"), p).ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT NULLIF((path)::TEXT, '') FROM t "+
		"WHERE NULLIF((path)::TEXT, '') IS NOT NULL GROUP BY 1 "+
		"ORDER BY percentile_cont(0.95) WITHIN GROUP (ORDER BY latency) "+
		"DESC NULLS LAST, 1 LIMIT 3", sql)
}

func TestSeriesQueryScalar(t *testing.T) {
	p := statementOf(t, &pb.ChartQuery{Metric: _count, GroupBy: "path"})
	b := sq.Select().From("t").Where(sq.GtOrEq{"ts": 1})

	sql, args, err := seriesQuery(b, p, "bucket", []string{"/a"}).ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT bucket, "+
		"CASE WHEN NULLIF((path)::TEXT, '') = ANY(?) "+
		"THEN NULLIF((path)::TEXT, '') END, "+
		"(count(*))::DOUBLE PRECISION FROM t WHERE ts >= ? GROUP BY 1, 2",
		sql)
	assert.Equal(t, []any{[]string{"/a"}, 1}, args)
}

func TestSeriesQueryArray(t *testing.T) {
	p := statementOf(t, &pb.ChartQuery{Metric: _count, GroupBy: "rule_ids"})

	sql, args, err := seriesQuery(sq.Select().From("t"), p, _noBucket,
		[]string{"r1"}).ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT 0::BIGINT, "+
		"CASE WHEN NULLIF(elements.element, '') = ANY(?) "+
		"THEN NULLIF(elements.element, '') END, "+
		"(count(*))::DOUBLE PRECISION FROM t CROSS JOIN LATERAL "+
		"(SELECT DISTINCT unnest(rule_ids)::TEXT AS element) AS elements "+
		"WHERE NULLIF(elements.element, '') = ANY(?) GROUP BY 1, 2", sql)
	assert.Equal(t, []any{[]string{"r1"}, []string{"r1"}}, args)
}
