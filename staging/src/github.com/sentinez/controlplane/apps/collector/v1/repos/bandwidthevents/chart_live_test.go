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

package bandwidtheventsrepo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	"github.com/sentinez/controlplane/pkg/chart"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _liveSum = pb.ChartMetric_CHART_METRIC_SUM

// liveRepo the repo of the database of SZ_TEST_PG_URI, skipped without, and
// the resource of its events: 3 periods of 10s of tcp and quic, delivered
// twice.
func liveRepo(t *testing.T) (*BandwidthEvents, string) {
	t.Helper()

	repo, err := New(context.Background(),
		tsstore.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	now := time.Now()
	resourceId := fmt.Sprintf("rsrc_%d", now.UnixNano())

	var events []*transportpb.BandwidthEvent
	for i := range 6 {
		events = append(events, &transportpb.BandwidthEvent{
			Id:         fmt.Sprintf("%s-%d", resourceId, i),
			ResourceId: resourceId,
			Protocol:   []string{"tcp", "quic"}[i%2],
			BytesIn:    100,
			BytesOut:   []int64{5 << 30, 1000}[i%2], // past an int32
			PacketsIn:  1,
			PacketsOut: 2,
			Timestamp: now.Add(-time.Duration(i/2) * 10 * time.Second).
				UnixMilli(),
		})
	}

	for range 2 {
		require.NoError(t, repo.Create(context.Background(), events...))
	}

	return repo, resourceId
}

func TestLiveChartValues(t *testing.T) {
	repo, resourceId := liveRepo(t)

	tests := []struct {
		name string
		give *pb.ChartQuery
		want map[string]float64
	}{
		{
			"bytes out",
			&pb.ChartQuery{Metric: _liveSum, Field: "bytes_out"},
			map[string]float64{"": 3*(5<<30) + 3*1000},
		},
		{
			"bytes in of a protocol",
			&pb.ChartQuery{Metric: _liveSum, Field: "bytes_in",
				Filters: []string{"protocol:tcp"}},
			map[string]float64{"": 300},
		},
		{
			"packets out by protocol",
			&pb.ChartQuery{Metric: _liveSum, Field: "packets_out",
				GroupBy: "protocol"},
			map[string]float64{"tcp": 6, "quic": 6},
		},
	}

	for _, tt := range tests {
		for _, overTime := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s %t", tt.name, overTime),
				func(t *testing.T) {
					assert.Equal(t, tt.want,
						liveTotals(t, repo, resourceId, tt.give, overTime))
				})
		}
	}
}

// liveTotals the sum of the points of each series of the chart q, by key.
func liveTotals(t *testing.T, repo *BandwidthEvents, resourceId string,
	q *pb.ChartQuery, overTime bool) map[string]float64 {
	t.Helper()

	plan, err := repo.ChartCatalog().Plan(q)
	require.NoError(t, err)

	window, err := histogram.WindowOf(nil, time.Now())
	require.NoError(t, err)

	req := chart.NewRequest(plan, []string{resourceId}, window, overTime)
	rows, err := repo.ChartRows(context.Background(), req)
	require.NoError(t, err)

	sums := map[string]float64{}
	for _, s := range req.Series(rows) {
		for _, p := range s.GetPoints() {
			sums[s.GetKey()] += p.GetValue()
		}
	}

	return sums
}
