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

package secruleeventsrepo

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
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveRepo the repo of the database of SZ_TEST_PG_URI, skipped without,
// and the resource of its events, of now.
func liveRepo(t *testing.T,
	now time.Time) (*SecRuleEvents, string) {
	t.Helper()

	ctx := context.Background()
	repo, err := NewSecRules(ctx, tsstore.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	resourceId := fmt.Sprintf("rsrc_%d", now.UnixNano())
	for i, ids := range [][]string{{"r1", "r1", "r2"}, {"r1"}, {}} {
		require.NoError(t, repo.Create(ctx, &secpb.SecRuleEvent{
			Id:                fmt.Sprintf("%s-%d", resourceId, i),
			ResourceId:        resourceId,
			MatchedSecruleIds: ids,
			MatchedTime:       now.UnixMilli(),
		}))
	}

	return repo, resourceId
}

// TestLiveChartArray: an event counts once in each of the rules it
// matched.
func TestLiveChartArray(t *testing.T) {
	now := time.Now()
	repo, resourceId := liveRepo(t, now)

	plan, err := repo.ChartCatalog().Plan(&pb.ChartQuery{
		Metric:  pb.ChartMetric_CHART_METRIC_COUNT,
		GroupBy: secpb.SecRuleEvent_MatchedSecruleIds,
	})
	require.NoError(t, err)

	window, err := histogram.WindowOf(nil, time.Now())
	require.NoError(t, err)
	req := chart.NewRequest(plan, []string{resourceId}, window,
		false /* overTime */)
	rows, err := repo.ChartRows(context.Background(), req)

	require.NoError(t, err)
	series := req.Series(rows)
	require.Len(t, series, 2)
	assert.Equal(t, "r1", series[0].GetKey())
	assert.InDelta(t, 2, series[0].GetPoints()[0].GetValue(), 0)
	assert.Equal(t, "r2", series[1].GetKey())
	assert.InDelta(t, 1, series[1].GetPoints()[0].GetValue(), 0)
}
