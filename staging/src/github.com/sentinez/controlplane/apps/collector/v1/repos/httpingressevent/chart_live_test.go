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

package httpingresseventrepo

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

// _liveTotal the live events: 90 served in 2ms, 10 in 200ms.
const _liveTotal = 100

func liveRepo(t *testing.T) (*HttpIngressEvent, string) {
	t.Helper()

	repo, err := New(context.Background(),
		tsstore.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	now := time.Now()
	resourceId := fmt.Sprintf("rsrc_%d", now.UnixNano())
	events := make([]*httppb.IngressEvent, 0, _liveTotal)
	for i := range _liveTotal {
		duration := int64(2_000)
		if i%10 == 0 {
			duration = 200_000
		}
		events = append(events, &httppb.IngressEvent{
			Id:             fmt.Sprintf("%s-%d", resourceId, i),
			ResourceId:     resourceId,
			Status:         200,
			DurationMicros: duration,
			RequestBytes:   10,
			ResponseBytes:  100,
			Timestamp: now.Add(-time.Duration(i) * 30 * time.Second).
				UnixMilli(),
		})
	}
	require.NoError(t, repo.Create(context.Background(), events...))

	return repo, resourceId
}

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

func liveTotal(t *testing.T, repo *HttpIngressEvent, resourceId string,
	q *pb.ChartQuery) float64 {
	t.Helper()

	plan, err := repo.ChartCatalog().Plan(q)
	require.NoError(t, err)

	window, err := histogram.WindowOf(nil, time.Now())
	require.NoError(t, err)
	req := chart.NewRequest(plan, []string{resourceId}, window,
		false /* overTime */)

	rows, err := repo.ChartRows(context.Background(), req)
	require.NoError(t, err)

	series := req.Series(rows)
	require.Len(t, series, 1)
	require.Len(t, series[0].GetPoints(), 1)

	return series[0].GetPoints()[0].GetValue()
}

// _everyEvent filters every event passes, which no view holds together.
var _everyEvent = []string{"path:", "user_agent:"}

// _liveValues the charts of the live events: the percentiles interpolated in
// their bucket, kept under the max.
var _liveValues = []struct {
	name string
	give *pb.ChartQuery
	want float64
}{
	{"p50", &pb.ChartQuery{Metric: pb.ChartMetric_CHART_METRIC_P50,
		Field: "duration_micros"}, 1_000 + 4_000*50.0/90},
	{"p95", &pb.ChartQuery{Metric: pb.ChartMetric_CHART_METRIC_P95,
		Field: "duration_micros"}, 100_000 + 150_000*5.0/10},
	{"p99 under the max", &pb.ChartQuery{
		Metric: pb.ChartMetric_CHART_METRIC_P99,
		Field:  "duration_micros"}, 200_000},
	{"bytes out", &pb.ChartQuery{Metric: pb.ChartMetric_CHART_METRIC_SUM,
		Field: "response_bytes"}, 100 * _liveTotal},
	{"avg bytes in", &pb.ChartQuery{Metric: pb.ChartMetric_CHART_METRIC_AVG,
		Field: "request_bytes"}, 10},
}

// TestLiveChartValues: the charts of the views, and of the events, are the
// values of the live events.
func TestLiveChartValues(t *testing.T) {
	repo, resourceId := liveRepo(t)
	refreshViews(t)

	for _, tt := range _liveValues {
		t.Run(tt.name, func(t *testing.T) {
			events := proto.CloneOf(tt.give)
			events.Filters = append(events.Filters, _everyEvent...)

			assert.InDelta(t, tt.want,
				liveTotal(t, repo, resourceId, tt.give), 1e-6, "views")
			assert.InDelta(t, tt.want,
				liveTotal(t, repo, resourceId, events), 1e-6, "events")
		})
	}
}

// liveIps a repo, and a resource with an event of each of ips.
func liveIps(t *testing.T, ips ...string) (*HttpIngressEvent, string) {
	t.Helper()

	events := make([]*httppb.IngressEvent, 0, len(ips))
	for _, ip := range ips {
		events = append(events, &httppb.IngressEvent{ClientIp: ip})
	}

	return liveEvents(t, events...)
}

// liveEvents a repo, and a resource of its own given events, stored as
// happening now.
func liveEvents(t *testing.T, events ...*httppb.IngressEvent,
) (*HttpIngressEvent, string) {
	t.Helper()

	ctx, now := context.Background(), time.Now()
	repo, err := New(ctx, tsstore.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	resourceId := fmt.Sprintf("rsrc_%d", now.UnixNano())
	for i, event := range events {
		event.Id = fmt.Sprintf("%s-%d", resourceId, i)
		event.ResourceId = resourceId
		event.Timestamp = now.UnixMilli()
	}
	require.NoError(t, repo.Create(ctx, events...))

	return repo, resourceId
}

// TestLiveChartByClientIp: the charts read from the views counting the client
// ips are those of the events.
func TestLiveChartByClientIp(t *testing.T) {
	repo, resourceId := liveIps(t, "a", "b", "b", "c", "c", "c")
	tests := []struct {
		name string
		give *pb.ChartQuery
		want float64
	}{
		{"of an ip", &pb.ChartQuery{
			Metric:  pb.ChartMetric_CHART_METRIC_COUNT,
			Filters: []string{"client_ip:c"}}, 3},
		{"distinct", &pb.ChartQuery{
			Metric: pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT,
			Field:  "client_ip"}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanned := proto.CloneOf(tt.give)
			scanned.Filters = append(scanned.Filters, _everyEvent...)

			assert.Equal(t, tt.want,
				liveTotal(t, repo, resourceId, tt.give), "views")
			assert.Equal(t, tt.want,
				liveTotal(t, repo, resourceId, scanned), "events")
		})
	}
}

// TestLiveChartByTLSGroup: the charts of the key exchange groups are the
// same from the tls views and from the events.
func TestLiveChartByTLSGroup(t *testing.T) {
	count := pb.ChartMetric_CHART_METRIC_COUNT
	repo, resourceId := liveEvents(t,
		&httppb.IngressEvent{TlsGroup: "X25519MLKEM768"},
		&httppb.IngressEvent{TlsGroup: "X25519MLKEM768"},
		&httppb.IngressEvent{TlsGroup: "x25519"},
		&httppb.IngressEvent{})
	refreshViews(t)

	tests := []struct {
		name string
		give *pb.ChartQuery
		want float64
	}{
		{"post-quantum", &pb.ChartQuery{Metric: count,
			Filters: []string{"tls_group|contains:MLKEM"}}, 2},
		{"classical", &pb.ChartQuery{Metric: count,
			Filters: []string{"tls_group:x25519"}}, 1},
		{"without tls", &pb.ChartQuery{Metric: count,
			Filters: []string{"tls_group:"}}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanned := proto.CloneOf(tt.give)
			scanned.Filters = append(scanned.Filters, _everyEvent...)

			assert.Equal(t, tt.want,
				liveTotal(t, repo, resourceId, tt.give), "views")
			assert.Equal(t, tt.want,
				liveTotal(t, repo, resourceId, scanned), "events")
		})
	}
}

// TestLiveVisitors: the points are those of the most frequent client ips, the
// total counts the others too.
func TestLiveVisitors(t *testing.T) {
	ctx := context.Background()
	repo, resourceId := liveIps(t, "a", "b", "b", "c", "c", "c")

	got, err := repo.Visitors(ctx, &histogram.Filter{
		ResourceIds: []string{resourceId}}, 2)
	require.NoError(t, err)

	assert.Equal(t, int64(3), got.Total)
	require.Len(t, got.Points, 2)
	assert.Equal(t, "c", got.Points[0].Value)
	assert.Equal(t, int64(3), got.Points[0].Total)
	assert.Equal(t, "b", got.Points[1].Value)

	none, err := repo.Visitors(ctx, &histogram.Filter{
		ResourceIds: []string{resourceId + "-none"}}, 2)
	require.NoError(t, err)
	assert.Empty(t, none.Points)
	assert.Zero(t, none.Total)
}
