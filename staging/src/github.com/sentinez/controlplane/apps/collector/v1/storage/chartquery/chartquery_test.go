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
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	"github.com/sentinez/controlplane/pkg/chart"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_count    = pb.ChartMetric_CHART_METRIC_COUNT
	_distinct = pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT
	_sum      = pb.ChartMetric_CHART_METRIC_SUM
	_avg      = pb.ChartMetric_CHART_METRIC_AVG
)

var _testSpec = Spec{
	Columns: eventsql.Columns{Fields: []eventsql.Field{
		eventsql.Column("path"),
		eventsql.TypedColumn("status", dbx.Int4),
		eventsql.TypedColumn("rule_ids", dbx.TextArr),
	}},
	Measures: []Measure{{
		Field:   eventsql.TypedColumn("latency", dbx.Int8),
		Unit:    pb.ChartUnit_CHART_UNIT_MICROSECONDS,
		Buckets: []int64{10, 100},
	}},
}

var (
	_dialect = tsstore.Dialect{}
	_events  = es.Table{Read: readEvents}
	_view    = es.Table{Read: readView, Rolled: true}
)

// readEvents and readView read the parts as an engine does: over events, and
// over the rows of a view, whose counts are summed.
func readEvents(p es.Part) string {
	return string(p.Fn) + "(" + p.Expr + ")"
}

func readView(p es.Part) string {
	if p.Fn == es.Count {
		return "sum(" + p.As + ")::BIGINT"
	}

	return string(p.Fn) + "(" + p.As + ")"
}

func TestStatementAggregate(t *testing.T) {
	tests := []struct {
		name       string
		give       *pb.ChartQuery
		wantEvents string
		wantView   string
	}{
		{
			"count", &pb.ChartQuery{Metric: _count}, "count(*)",
			"sum(total)::BIGINT",
		},
		{
			"distinct", &pb.ChartQuery{Metric: _distinct, Field: "path"},
			"count(DISTINCT (path))", "count(DISTINCT (path))",
		},
		{
			"sum", &pb.ChartQuery{Metric: _sum, Field: "latency"},
			"sum(latency)", "sum(latency_sum)",
		},
		{
			"avg", &pb.ChartQuery{Metric: _avg, Field: "latency"},
			"sum(latency)::DOUBLE PRECISION / NULLIF(count(latency), 0)",
			"sum(latency_sum)::DOUBLE PRECISION / " +
				"NULLIF(sum(latency_count)::BIGINT, 0)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := statementOf(t, tt.give)

			assert.Equal(t, tt.wantEvents, st.agg(_events, _dialect))
			assert.Equal(t, tt.wantView, st.agg(_view, _dialect))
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

			st, err := _testSpec.statement(p)
			require.NoError(t, err, "%s of %q", metric, field)
			assert.NotEmpty(t, st.agg(_events, _dialect))
			assert.NotEmpty(t, st.agg(_view, _dialect))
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

// sourceOf the source of the rows b, in the dialect of the tests.
func sourceOf(b sq.SelectBuilder, agg, bucket string) *source {
	return &source{dialect: _dialect, rows: b, agg: agg, bucket: bucket}
}

func TestTopQuery(t *testing.T) {
	p := statementOf(t, &pb.ChartQuery{
		Metric: _avg, Field: "latency", GroupBy: "path", Limit: 3})

	src := sourceOf(sq.Select().From("t"), p.agg(_events, _dialect), "")
	sql, _, err := topQuery(src, p).ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT NULLIF((path)::TEXT, '') FROM t "+
		"WHERE NULLIF((path)::TEXT, '') IS NOT NULL GROUP BY 1 "+
		"ORDER BY sum(latency)::DOUBLE PRECISION / "+
		"NULLIF(count(latency), 0) DESC NULLS LAST, 1 LIMIT 3", sql)
}

func TestSeriesQueryScalar(t *testing.T) {
	p := statementOf(t, &pb.ChartQuery{Metric: _count, GroupBy: "path"})
	b := sq.Select().From("t").Where(sq.GtOrEq{"ts": 1})

	src := sourceOf(b, "count(*)", "bucket")
	sql, args, err := seriesQuery(src, p, []string{"/a"}).ToSql()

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

	src := sourceOf(sq.Select().From("t"), "count(*)", "0::BIGINT")
	sql, args, err := seriesQuery(src, p, []string{"r1"}).ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT 0::BIGINT, "+
		"CASE WHEN NULLIF(elements.element, '') = ANY(?) "+
		"THEN NULLIF(elements.element, '') END, "+
		"(count(*))::DOUBLE PRECISION FROM t CROSS JOIN LATERAL "+
		"(SELECT DISTINCT unnest(rule_ids)::TEXT AS element) AS elements "+
		"WHERE NULLIF(elements.element, '') = ANY(?) GROUP BY 1, 2", sql)
	assert.Equal(t, []any{[]string{"r1"}, []string{"r1"}}, args)
}
