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

package analyticsvc

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	eventsrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/events"
	egressrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpegressevents"
	ingressrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpingressevent"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const _liveKept = 400

// writeKept stores _liveKept events of resourceId over the hours before now.
func writeKept(t *testing.T, resourceId string, now time.Time) {
	t.Helper()

	ctx, engine := context.Background(), tsstore.New(dbxtest.LiveConfig(t))
	ingress, err := ingressrepo.New(ctx, engine)
	require.NoError(t, err)
	egress, err := egressrepo.New(ctx, engine)
	require.NoError(t, err)

	in := make([]*httppb.IngressEvent, 0, _liveKept)
	out := make([]*httppb.EgressEvent, 0, _liveKept)
	for i := range _liveKept {
		id := fmt.Sprintf("%s-%d", resourceId, i)
		at := now.Add(-time.Duration(i) * 43 * time.Second).UnixMilli()
		in = append(in, &httppb.IngressEvent{
			Id: id, ResourceId: resourceId, Timestamp: at,
			Status:         []int32{200, 404, 503}[i%3],
			Path:           fmt.Sprintf("/%d", i%7*(i%3)),
			ClientIp:       fmt.Sprintf("10.0.0.%d", i%11),
			Fingerprint:    fmt.Sprintf("ja4_%d", i%4),
			DurationMicros: int64(1000 + i*977%90000)})
		out = append(out, &httppb.EgressEvent{
			Id: id, ResourceId: resourceId, Timestamp: at, Status: 200,
			Upstream:      fmt.Sprintf("http://o%d", i%2),
			LatencyMicros: int64(100 * i)})
	}
	require.NoError(t, ingress.Create(ctx, in...))
	require.NoError(t, egress.Create(ctx, out...))
}

// liveChartCalls charts of every kind of rows: of the views, and of the
// events.
func liveChartCalls() map[string]func(context.Context, *AnalyticService,
	keptRange) (proto.Message, error) {
	const duration = httppb.IngressEvent_DurationMicros

	return map[string]func(context.Context, *AnalyticService,
		keptRange) (proto.Message, error){
		"p95": chartCall(
			&pb.ChartQuery{Metric: _p95, Field: duration}, true),
		"average, grouped": chartCall(&pb.ChartQuery{Metric: _avg,
			Field: duration, GroupBy: "path", Limit: 3}, true),
		"events, grouped": chartCall(&pb.ChartQuery{Metric: _count,
			GroupBy: "fingerprint", Limit: 2}, true),
	}
}

// TestLiveKeptReads: with a cache every read of the database answers what it
// does without.
func TestLiveKeptReads(t *testing.T) {
	ctx, conf := context.Background(), dbxtest.LiveConfig(t)
	events, err := eventsrepo.New(ctx, conf)
	require.NoError(t, err)
	now := time.Now().UTC()
	resources := []string{fmt.Sprintf("rsrc_a%d", now.UnixNano()),
		fmt.Sprintf("rsrc_b%d", now.UnixNano())}
	for _, id := range resources {
		writeKept(t, id, now)
	}
	refreshMatching(t, month{start: now, end: now},
		"user_view_name ~ 'http(in|e)gress'")

	direct := New(nil, nil, nil, events, nil, nil, nil)
	requireAllCounted(t, direct, resources)
	kept := New(nil, nil, nil, events, nil, nil, partcache.New(32<<20))
	calls := liveChartCalls()
	maps.Copy(calls, _keptCalls)
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(7, 8)) //nolint:gosec // a test
			for range 12 {
				rg := liveRange(r, now, resources)
				want, err := call(ctx, direct, rg)
				require.NoError(t, err)
				for range 2 {
					got, err := call(ctx, kept, rg)
					require.NoError(t, err)
					require.True(t, proto.Equal(want, got),
						"%+v\nwant %v\ngot %v", rg, want, got)
				}
			}
		})
	}
}

// requireAllCounted: the views hold the events writeKept stored.
func requireAllCounted(t *testing.T, srv *AnalyticService,
	resources []string) {
	t.Helper()

	const day = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS
	resp, err := srv.GetEventHistogram(t.Context(),
		&pb.GetEventHistogramRequest{Kind: _ingress, ResourceIds: resources,
			Resolution: day})
	require.NoError(t, err)

	var total int64
	for _, point := range resp.GetPoints() {
		total += point.GetTotal()
	}
	require.EqualValues(t, len(resources)*_liveKept, total)
}

// liveRange a random range over the events of resources, up to a bucket or
// so before now: no event is late.
func liveRange(r *rand.Rand, now time.Time, resources []string) keptRange {
	rg := randomRange(r, now)
	rg.resolution = []typepb.HistogramResolution{
		typepb.HistogramResolution_HISTOGRAM_RESOLUTION_5_MINUTES,
		typepb.HistogramResolution_HISTOGRAM_RESOLUTION_1_HOUR,
		typepb.HistogramResolution_HISTOGRAM_RESOLUTION_3_HOURS,
		typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS,
	}[r.IntN(4)]
	rg.resources = [][]string{resources, resources[:1],
		resources[1:]}[r.IntN(3)]
	if rg.from != nil {
		to := rg.to.AsTime()
		rg.from = timestamppb.New(
			to.Add(-time.Duration(1+r.IntN(300)) * time.Minute))
	}

	return rg
}
