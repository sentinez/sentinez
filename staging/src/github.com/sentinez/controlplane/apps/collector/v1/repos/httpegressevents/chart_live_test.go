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
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/pkg/szstorage/dbx/dbxtest"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_liveCount = pb.ChartMetric_CHART_METRIC_COUNT
	_liveTotal = 60
)

// liveRepo the repo of the database of SZ_TEST_PG_URI, skipped without,
// and the resource of its _liveTotal events, over the last 50 minutes.
func liveRepo(t *testing.T) (*HttpEgressEvents, string) {
	t.Helper()

	repo, err := New(context.Background(), dbxtest.LiveConfig(t))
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

// refreshView materializes the events inserted late, in buckets the view
// of minutes holds already.
func refreshView(t *testing.T) {
	t.Helper()

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("SZ_TEST_PG_URI"))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close(ctx)) }()

	_, err = conn.Exec(ctx, "CALL refresh_continuous_aggregate("+
		"'dev_sentinez_analytic_httpegress_events_1m', NULL, NULL)")
	require.NoError(t, err)
}

func liveChart(t *testing.T, repo *HttpEgressEvents,
	resourceId string, q *pb.ChartQuery,
	overTime bool) []*pb.ChartSeries {
	t.Helper()

	plan, err := repo.ChartCatalog().Plan(q)
	require.NoError(t, err)

	window, err := histogram.WindowOf(nil, time.Now())
	require.NoError(t, err)
	req := &chart.Request{
		Plan: plan,
		Events: &eventfilter.Filter{
			ResourceIds: []string{resourceId},
			From:        window.From, To: window.To,
			Matches: plan.Matches,
		},
	}
	if overTime {
		req.Window = window
	}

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

// TestLiveChartViewsMatchEvents: a chart without a filter reads the views,
// one with a filter every event passes (their method is empty) the table.
func TestLiveChartViewsMatchEvents(t *testing.T) {
	repo, resourceId := liveRepo(t)
	refreshView(t)

	views := liveChart(t, repo, resourceId, &pb.ChartQuery{
		Metric: _liveCount, GroupBy: "status", Limit: 2}, true /* overTime */)
	events := liveChart(t, repo, resourceId, &pb.ChartQuery{
		Metric: _liveCount, GroupBy: "status", Limit: 2,
		Filters: []string{"method:"}}, true /* overTime */)

	require.Len(t, views, 3)
	assert.Equal(t, map[string]float64{"200": 30, "404": 15, "": 15},
		totals(views))
	assert.Equal(t, totals(views), totals(events))
	require.Len(t, events, 3)
	for i := range views {
		assert.Equal(t, values(views[i]), values(events[i]))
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

	for _, tt := range _liveValues {
		t.Run(tt.name, func(t *testing.T) {
			got := liveChart(t, repo, resourceId, tt.give,
				false /* overTime */)

			assert.Equal(t, tt.want, totals(got))
		})
	}
}

func TestLiveChartP95MatchesLatency(t *testing.T) {
	repo, resourceId := liveRepo(t)

	series := liveChart(t, repo, resourceId, &pb.ChartQuery{
		Metric: pb.ChartMetric_CHART_METRIC_P95, Field: "latency_micros",
		GroupBy: "upstream"}, false /* overTime */)
	latencies, err := repo.Latency(context.Background(),
		&eventfilter.Filter{ResourceIds: []string{resourceId}})
	require.NoError(t, err)

	got := totals(series)
	for _, l := range latencies {
		assert.InDelta(t, l.GetP95Micros(), got[l.GetUpstream()], 1)
	}
}
