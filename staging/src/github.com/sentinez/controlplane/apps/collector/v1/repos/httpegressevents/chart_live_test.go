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

package httpegresseventsrepo

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	"github.com/sentinez/controlplane/pkg/chart"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

const (
	_liveCount = pb.ChartMetric_CHART_METRIC_COUNT
	_liveTotal = 60
)

// liveRepo the repo of the database of SZ_TEST_PG_URI, skipped without,
// and the resource of its _liveTotal events, over the last 50 minutes.
func liveRepo(t *testing.T) (*HttpEgressEvents, string) {
	t.Helper()

	repo, err := New(context.Background(),
		tsstore.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	now := time.Now()
	resourceId := fmt.Sprintf("rsrc_%d", now.UnixNano())
	events := make([]*httppb.EgressEvent, 0, _liveTotal)
	for i := range _liveTotal {
		events = append(events, &httppb.EgressEvent{
			Id:            fmt.Sprintf("%s-%d", resourceId, i),
			ResourceId:    resourceId,
			Status:        []int32{200, 200, 404, 502}[i%4],
			Upstream:      []string{"a", "b", ""}[i%3],
			LatencyMicros: int64(i + 1),
			ContentLength: int64(i%2) - 1,
			Timestamp: now.Add(-time.Duration(i) * 50 * time.Second).
				UnixMilli(),
		})
	}
	require.NoError(t, repo.Create(context.Background(), events...))

	return repo, resourceId
}

// refreshViews materializes the events inserted late, in buckets the views
// of the table hold already.
func refreshViews(t *testing.T) {
	t.Helper()

	ctx, now := context.Background(), time.Now()
	conn, err := pgx.Connect(ctx, os.Getenv("SZ_TEST_PG_URI"))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close(ctx)) }()

	table, err := postgres.New(dbxtest.LiveConfig(t)).Table(
		_spec.Table.Schema.Table)
	require.NoError(t, err)
	rows, err := conn.Query(ctx, "SELECT view_name::TEXT "+
		"FROM timescaledb_information.continuous_aggregates "+
		"WHERE view_name LIKE $1 || '%' "+
		"ORDER BY view_name LIKE '%\\_5m' DESC", // the base views first
		table.String())
	require.NoError(t, err)
	views, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.NotEmpty(t, views)

	for _, view := range views {
		// the job of the view may be refreshing it
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			_, err := conn.Exec(ctx, fmt.Sprintf(
				"CALL refresh_continuous_aggregate('%s', %d, %d)", view,
				now.Add(-48*time.Hour).UnixMilli(), now.UnixMilli()))
			assert.NoError(c, err)
		}, time.Minute, 100*time.Millisecond)
	}
}

func liveChart(t *testing.T, repo *HttpEgressEvents,
	resourceId string, q *pb.ChartQuery,
	overTime bool) []*pb.ChartSeries {
	t.Helper()

	plan, err := repo.ChartCatalog().Plan(q)
	require.NoError(t, err)

	window, err := histogram.WindowOf(nil, time.Now())
	require.NoError(t, err)
	req := chart.NewRequest(plan, []string{resourceId}, window, overTime)

	rows, err := repo.ChartRows(context.Background(), req)
	require.NoError(t, err)

	return req.Series(rows)
}

// totals the sum of the points of each series, by key.
func totals(series []*pb.ChartSeries) map[string]float64 {
	sums := map[string]float64{}
	for _, s := range series {
		for _, p := range s.GetPoints() {
			sums[s.GetKey()] += p.GetValue()
		}
	}

	return sums
}

// _everyEvent filters every event passes (their path and protocol are
// empty), which no view holds together.
var _everyEvent = []string{"path:", "protocol:"}

// _viewQueries charts read of the views.
var _viewQueries = []*pb.ChartQuery{
	{Metric: _liveCount},
	{Metric: _liveCount, GroupBy: "status", Limit: 2},
	{Metric: _liveCount, GroupBy: "upstream"},
	{Metric: _liveCount, GroupBy: "upstream", Filters: []string{"status:200"}},
	{Metric: pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT, Field: "upstream",
		GroupBy: "status"},
	{Metric: pb.ChartMetric_CHART_METRIC_SUM, Field: "latency_micros",
		GroupBy: "upstream", Limit: 1},
	{Metric: pb.ChartMetric_CHART_METRIC_AVG, Field: "latency_micros",
		GroupBy: "status", Limit: 2},
	{Metric: pb.ChartMetric_CHART_METRIC_AVG, Field: "content_length"},
	{Metric: pb.ChartMetric_CHART_METRIC_MIN, Field: "latency_micros"},
	{Metric: pb.ChartMetric_CHART_METRIC_P50, Field: "latency_micros"},
	{Metric: pb.ChartMetric_CHART_METRIC_P95, Field: "latency_micros",
		GroupBy: "upstream"},
	{Metric: _liveCount, GroupBy: "upstream",
		Filters: []string{"status|gte:500"}},
	{Metric: pb.ChartMetric_CHART_METRIC_MAX, Field: "content_length",
		GroupBy: "content_type"},
}

// TestLiveChartViewsMatchEvents: the charts of the views are those of the
// events.
func TestLiveChartViewsMatchEvents(t *testing.T) {
	repo, resourceId := liveRepo(t)
	refreshViews(t)

	for _, q := range _viewQueries {
		events := proto.CloneOf(q)
		events.Filters = append(events.Filters, _everyEvent...)

		for _, overTime := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s %t", q, overTime), func(t *testing.T) {
				got := liveChart(t, repo, resourceId, q, overTime)
				want := liveChart(t, repo, resourceId, events, overTime)

				require.Len(t, got, len(want))
				for i := range want {
					assert.Equal(t, want[i].GetKey(), got[i].GetKey())
					assert.InDeltaSlice(t, values(want[i]), values(got[i]),
						1e-6)
				}
			})
		}
	}
}

func values(s *pb.ChartSeries) []float64 {
	got := make([]float64, 0, len(s.GetPoints()))
	for _, p := range s.GetPoints() {
		got = append(got, p.GetValue())
	}

	return got
}

// _liveValues the totals of the series of charts of the live events.
var _liveValues = []struct {
	name string
	give *pb.ChartQuery
	want map[string]float64
}{
	{
		"whole count", &pb.ChartQuery{Metric: _liveCount},
		map[string]float64{"": _liveTotal},
	},
	{
		"empty values are other",
		&pb.ChartQuery{Metric: _liveCount, GroupBy: "upstream"},
		map[string]float64{"a": 20, "b": 20, "": 20},
	},
	{
		"distinct",
		&pb.ChartQuery{Field: "status",
			Metric: pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT},
		map[string]float64{"": 3},
	},
	{
		"max",
		&pb.ChartQuery{Field: "latency_micros",
			Metric: pb.ChartMetric_CHART_METRIC_MAX},
		map[string]float64{"": _liveTotal},
	},
	{
		"percentile in the first bucket, kept under the max",
		&pb.ChartQuery{Field: "latency_micros",
			Metric: pb.ChartMetric_CHART_METRIC_P50},
		map[string]float64{"": _liveTotal},
	},
	{
		"filtered",
		&pb.ChartQuery{Metric: _liveCount,
			Filters: []string{"status:502"}},
		map[string]float64{"": 15},
	},
	{
		"streamed bodies have no length",
		&pb.ChartQuery{Field: "content_length",
			Metric: pb.ChartMetric_CHART_METRIC_MIN},
		map[string]float64{"": 0},
	},
}

func TestLiveChartValues(t *testing.T) {
	repo, resourceId := liveRepo(t)
	refreshViews(t)

	for _, tt := range _liveValues {
		t.Run(tt.name, func(t *testing.T) {
			got := liveChart(t, repo, resourceId, tt.give,
				false /* overTime */)

			assert.Equal(t, tt.want, totals(got))
		})
	}
}
