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
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// keptEvent an event of keptEvents.
type keptEvent struct {
	at               time.Time
	resource, path   string
	clientIp, origin string
	status           int32
}

// keptEvents an event table computed by hand, counting its reads.
type keptEvents struct {
	analyticrepos.IngressReader
	events []keptEvent
	reads  int
}

// keptEgress the latency of keptEvents.
type keptEgress struct {
	analyticrepos.EgressReader
	events *keptEvents
}

func randomEvents(r *rand.Rand, now time.Time) *keptEvents {
	events := &keptEvents{}
	for range 4000 {
		// as many in the last minutes as in the last days
		age := time.Duration(float64(20*24*time.Hour) *
			r.Float64() * r.Float64() * r.Float64() * r.Float64())
		events.events = append(events.events, keptEvent{
			at:       now.Add(-age),
			resource: fmt.Sprintf("rsrc_%d", r.IntN(3)),
			path:     fmt.Sprintf("/%d", min(r.IntN(9), r.IntN(9))),
			clientIp: fmt.Sprintf("192.0.2.%d", r.IntN(20)),
			origin:   fmt.Sprintf("http://o%d", r.IntN(2)),
			status:   int32(200 + 100*r.IntN(3)),
		})
	}

	return events
}

// of the events of resources from from to to, matching the paths of matches.
func (e *keptEvents) of(resources []string, from, to time.Time,
	matches []eventfilter.Match) []keptEvent {
	e.reads++

	var found []keptEvent
	for _, event := range e.events {
		if !event.at.Before(from) && (to.IsZero() || event.at.Before(to)) &&
			slices.Contains(resources, event.resource) &&
			!slices.ContainsFunc(matches, func(m eventfilter.Match) bool {
				return m.Value != event.path
			}) {
			found = append(found, event)
		}
	}

	return found
}

// tally the points of the events of filter, by the series pointOf gives.
func (e *keptEvents) tally(filter *histogram.Filter,
	matches []eventfilter.Match, pointOf func(keptEvent) histogram.Point,
) ([]*histogram.Point, histogram.Window, error) {
	w, err := histogram.WindowOf(filter, time.Now())
	if err != nil {
		return nil, w, err
	}

	totals := map[histogram.Point]int64{}
	for _, event := range e.of(filter.ResourceIds, w.From, w.To, matches) {
		point := pointOf(event)
		point.Time = event.at.Truncate(w.Bucket())
		point.ResourceId = event.resource
		totals[point]++
	}

	var points []*histogram.Point
	for point, total := range totals {
		point.Total = total
		points = append(points, &point)
	}
	slices.SortFunc(points, func(a, b *histogram.Point) int {
		return cmp.Or(a.Time.Compare(b.Time), cmp.Compare(b.Total, a.Total),
			cmp.Compare(a.ResourceId, b.ResourceId),
			cmp.Compare(a.Value, b.Value))
	})

	return points, w, nil
}

func (e *keptEvents) Histogram(_ context.Context, filter *histogram.Filter,
	events *eventfilter.Filter) ([]*histogram.Point, error) {
	var matches []eventfilter.Match
	if events != nil {
		matches = events.Matches
	}
	points, w, err := e.tally(filter, matches,
		func(e keptEvent) histogram.Point {
			return histogram.Point{Key: e.status}
		})

	return w.Fill(points, filter.ResourceIds), err
}

func byClientIp(e keptEvent) histogram.Point {
	return histogram.Point{Value: e.clientIp}
}

func (e *keptEvents) UniqueVisitors(_ context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	points, w, err := e.tally(filter, nil, byClientIp)

	distinct := map[histogram.Point]int64{}
	for _, p := range points {
		distinct[histogram.Point{Time: p.Time, ResourceId: p.ResourceId}]++
	}
	points = nil
	for point, total := range distinct {
		point.Total = total
		points = append(points, &point)
	}

	return w.Fill(points, filter.ResourceIds), err
}

func (e *keptEvents) Visitors(_ context.Context, filter *histogram.Filter,
	limit uint64) (*collectorrepos.Visitors, error) {
	points, _, err := e.tally(filter, nil, byClientIp)

	return &collectorrepos.Visitors{Total: int64(len(points)),
		Points: points[:min(len(points), int(limit))]}, err
}

func (e *keptEvents) TopValues(_ context.Context, filter *eventfilter.Filter,
	names []string, limit uint64) (*collectorrepos.TopValues, error) {
	events := e.of(filter.ResourceIds, filter.From, filter.To, filter.Matches)
	top := &collectorrepos.TopValues{Total: int64(len(events))}
	for _, name := range names {
		field := &collectorrepos.FieldValues{Field: name}
		for _, key := range topPaths(events, int(limit)) {
			field.Values = append(field.Values,
				&collectorrepos.Value{Value: key, Total: 1})
		}
		top.Fields = append(top.Fields, field)
	}

	return top, nil
}

// topPaths the limit most frequent paths of events, the most first.
func topPaths(events []keptEvent, limit int) []string {
	totals := map[string]int{}
	for _, event := range events {
		totals[event.path]++
	}
	paths := slices.SortedFunc(maps.Keys(totals), func(a, b string) int {
		return cmp.Or(cmp.Compare(totals[b], totals[a]), cmp.Compare(a, b))
	})

	return paths[:min(len(paths), limit)]
}

func (e *keptEvents) ChartCatalog() chart.Catalog {
	return chart.Catalog{Dimensions: []eventfilter.Field{
		{Name: "path"}, {Name: "client_ip"}}}
}

func (e *keptEvents) charted(req *chart.Request) []keptEvent {
	return e.of(req.Events.ResourceIds, req.Window.From, req.Window.To,
		req.Events.Matches)
}

func (e *keptEvents) ChartKeys(_ context.Context,
	req *chart.Request) ([]string, error) {
	if req.Plan.GroupBy == "" {
		return []string{""}, nil
	}

	return topPaths(e.charted(req), req.Plan.Limit), nil
}

func (e *keptEvents) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	keys := req.Keys
	if keys == nil {
		keys, _ = e.ChartKeys(ctx, req)
	}

	type cell struct {
		millis int64
		key    string
	}
	ips := map[cell]map[string]float64{}
	for _, event := range e.charted(req) {
		var at cell
		if req.OverTime {
			at.millis = event.at.Truncate(req.Window.Bucket()).UnixMilli()
		}
		if req.Plan.GroupBy != "" {
			at.key = event.path
		}
		if !slices.Contains(keys, at.key) {
			at.key = "other"
		}
		if ips[at] == nil {
			ips[at] = map[string]float64{}
		}
		ips[at][event.clientIp]++
	}

	rows := &chart.Rows{Keys: keys}
	for at, counts := range ips {
		rows.Rows = append(rows.Rows, rowOfCell(req, at.millis, at.key, counts))
	}

	return rows, nil
}

func rowOfCell(req *chart.Request, millis int64, key string,
	counts map[string]float64) *chart.Row {
	value := float64(len(counts))
	if req.Plan.Metric == _count {
		value = 0
		for _, count := range counts {
			value += count
		}
	}

	row := &chart.Row{Millis: millis, Value: &value}
	if key != "other" {
		row.Key = &key
	}

	return row
}

func (e keptEgress) Latency(_ context.Context,
	filter *eventfilter.Filter) ([]*pb.UpstreamLatency, error) {
	totals := map[string]int64{}
	for _, event := range e.events.of(filter.ResourceIds, filter.From,
		filter.To, filter.Matches) {
		totals[event.origin]++
	}

	var rows []*pb.UpstreamLatency
	for _, origin := range slices.Sorted(maps.Keys(totals)) {
		rows = append(rows, &pb.UpstreamLatency{
			Upstream: origin, Total: totals[origin]})
	}

	return rows, nil
}

func keptService(events *keptEvents, size int64) *AnalyticService {
	return New(nil, nil, nil, &analyticrepos.Events{
		HttpIngress: events, HttpEgress: keptEgress{events: events},
	}, nil, nil, partcache.New(size))
}

// keptRange a random range of a request.
type keptRange struct {
	resolution typepb.HistogramResolution
	resources  []string
	filters    []string
	from, to   *timestamppb.Timestamp
}

func randomRange(r *rand.Rand, now time.Time) keptRange {
	// but the first one, unspecified
	all := slices.Sorted(maps.Keys(typepb.HistogramResolution_name))[1:]
	rg := keptRange{resolution: typepb.HistogramResolution(
		all[r.IntN(len(all))])}
	for _, i := range r.Perm(3)[:1+r.IntN(3)] {
		rg.resources = append(rg.resources, fmt.Sprintf("rsrc_%d", i))
	}
	if r.IntN(3) == 0 {
		rg.filters = []string{fmt.Sprintf("path:/%d", r.IntN(5))}
	}

	// the end is always given: two calls may be on both sides of a bucket
	to := now.Add(-time.Duration(r.IntN(5)) * 7 * time.Minute)
	rg.to = timestamppb.New(to)
	if r.IntN(2) == 0 {
		rg.from = timestamppb.New(to.Add(
			-time.Duration(1+r.IntN(600)) * time.Minute))
	}

	return rg
}

// _keptCalls every read kept in memory.
var _keptCalls = map[string]func(context.Context, *AnalyticService,
	keptRange) (proto.Message, error){
	"histogram": func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		return s.GetEventHistogram(ctx, &pb.GetEventHistogramRequest{
			Kind: _ingress, Resolution: r.resolution, From: r.from, To: r.to,
			ResourceIds: r.resources, Filters: r.filters})
	},
	"unique visitors": func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		return s.GetUniqueVisitorHistogram(ctx,
			&pb.GetUniqueVisitorHistogramRequest{Resolution: r.resolution,
				From: r.from, To: r.to, ResourceIds: r.resources})
	},
	"visitors": func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		return s.ListVisitors(ctx, &pb.ListVisitorsRequest{
			Resolution: r.resolution, From: r.from, To: r.to,
			ResourceIds: r.resources, Limit: 5})
	},
	"top values": func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		return s.GetEventTopValues(ctx, &pb.GetEventTopValuesRequest{
			Kind: _ingress, From: r.from, To: r.to, Filters: r.filters,
			ResourceIds: r.resources, Fields: []string{"path"}})
	},
	"latency": func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		return s.GetEgressLatency(ctx, &pb.GetEgressLatencyRequest{
			Selection: &pb.EventSelection{From: r.from, To: r.to,
				ResourceIds: r.resources, Filters: r.filters}})
	},
	"chart":           chartCall(&pb.ChartQuery{Metric: _count}, true),
	"chart, distinct": chartCall(_distinctIps, true),
	"chart, grouped": chartCall(&pb.ChartQuery{
		Metric: _count, GroupBy: "path", Limit: 3}, true),
	"chart, one value": chartCall(_distinctIps, false),
	"chart, top": chartCall(&pb.ChartQuery{
		Metric: _count, GroupBy: "path", Limit: 3}, false),
}

var _distinctIps = &pb.ChartQuery{Metric: _distinct, Field: "client_ip"}

func chartCall(q *pb.ChartQuery, overTime bool) func(context.Context,
	*AnalyticService, keptRange) (proto.Message, error) {
	return func(ctx context.Context, s *AnalyticService,
		r keptRange) (proto.Message, error) {
		query := proto.CloneOf(q)
		query.Kind, query.Filters = _ingress, r.filters

		return s.QueryChart(ctx, &pb.QueryChartRequest{Query: query,
			TimeSeries: overTime, Resolution: r.resolution, From: r.from,
			To: r.to, ResourceIds: r.resources})
	}
}

// TestKeptReadsAreThoseOfTheEvents: with a cache every read answers what it
// does without, whatever was read before, of other resources included.
func TestKeptReadsAreThoseOfTheEvents(t *testing.T) {
	now := time.Now()
	events := randomEvents(rand.New(rand.NewPCG(3, 4)), //nolint:gosec
		now)
	direct, kept := keptService(events, 0), keptService(events, 32<<20)

	for name, call := range _keptCalls {
		t.Run(name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(5, 6)) //nolint:gosec // a test
			var reads, keptReads int
			for range 150 {
				rg := randomRange(r, now)

				events.reads = 0
				want, err := call(t.Context(), direct, rg)
				require.NoError(t, err)
				reads += events.reads

				events.reads = 0
				got, err := call(t.Context(), kept, rg)
				require.NoError(t, err)
				keptReads += events.reads

				require.True(t, proto.Equal(want, got),
					"%+v\nwant %v\ngot %v", rg, want, got)

				// again: all in memory
				events.reads = 0
				got, err = call(t.Context(), kept, rg)
				require.NoError(t, err)
				require.True(t, proto.Equal(want, got), "%+v", rg)
				require.Zero(t, events.reads, "%+v", rg)
			}
			t.Logf("%d reads without cache, %d with", reads, keptReads)
		})
	}
}

// TestKeptLatencyIsNotShared: a caller changing its answer does not change
// the one in memory.
func TestKeptLatencyIsNotShared(t *testing.T) {
	now := time.Now()
	srv := keptService(&keptEvents{events: []keptEvent{{
		at: now.Add(-time.Minute), resource: "rsrc_0"}}}, 1<<20)
	req := &pb.GetEgressLatencyRequest{Selection: &pb.EventSelection{
		ResourceIds: []string{"rsrc_0"}}}

	first, err := srv.GetEgressLatency(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, first.GetUpstreams(), 1)
	first.Upstreams[0].Total = 100

	again, err := srv.GetEgressLatency(t.Context(), req)
	require.NoError(t, err)
	assert.Equal(t, int64(1), again.GetUpstreams()[0].GetTotal())
}

// TestKeptReadsWaitForNoTurn: what is in memory is answered while others
// hold every turn.
func TestKeptReadsWaitForNoTurn(t *testing.T) {
	srv := keptService(&keptEvents{}, 1<<20)
	rg := randomRange(rand.New(rand.NewPCG(5, 6)), //nolint:gosec // a test
		time.Now())
	for _, call := range _keptCalls {
		_, err := call(t.Context(), srv, rg)
		require.NoError(t, err)
	}
	for _, turn := range []*turns{srv.charts, srv.tops, srv.reads} {
		require.True(t, turn.sem.TryAcquire(4))
	}

	for name, call := range _keptCalls {
		_, err := call(t.Context(), srv, rg)
		assert.NoError(t, err, name)
	}
}
