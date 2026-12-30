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
	"math"
	"strconv"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/controlplane/pkg/chart"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// _recapTop the values kept of each top of a recap: the most groups a chart
// has.
const _recapTop = 10

const (
	_ingress   = pb.EventKind_EVENT_KIND_HTTP_INGRESS
	_egress    = pb.EventKind_EVENT_KIND_HTTP_EGRESS
	_secRule   = pb.EventKind_EVENT_KIND_SECRULE
	_rateLimit = pb.EventKind_EVENT_KIND_SECRATELIMIT
	_ruleset   = pb.EventKind_EVENT_KIND_SECRULESET
	_cdnRule   = pb.EventKind_EVENT_KIND_CDNRULE
	_waiting   = pb.EventKind_EVENT_KIND_WAITINGROOM
)

const (
	_count    = pb.ChartMetric_CHART_METRIC_COUNT
	_distinct = pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT
	_sum      = pb.ChartMetric_CHART_METRIC_SUM
	_avg      = pb.ChartMetric_CHART_METRIC_AVG
	_p95      = pb.ChartMetric_CHART_METRIC_P95
)

// recapReader reads the numbers of the recap of a month.
type recapReader struct {
	srv         *AnalyticService
	resourceIds []string
	window      histogram.Window
	// err the first error: the reads after it are skipped.
	err error
}

// recapSummary the summary of the events of the resources over m.
func (srv *AnalyticService) recapSummary(ctx context.Context,
	resourceIds []string, m month) (*pb.RecapSummary, error) {
	filter := &histogram.Filter{
		// buckets of 12 hours: a month is made of whole ones
		Resolution: typepb.HistogramResolution_HISTOGRAM_RESOLUTION_30_DAYS,
		From:       m.start,
		To:         m.end,
	}
	r := &recapReader{srv: srv, resourceIds: resourceIds,
		window: filter.Resolve(srv.recaps.now())}

	summary := &pb.RecapSummary{
		Traffic:  r.traffic(ctx),
		Security: r.security(ctx),
		Delivery: r.delivery(ctx),
	}

	return summary, r.err
}

func (r *recapReader) traffic(ctx context.Context) *pb.RecapTraffic {
	t := &pb.RecapTraffic{Days: r.days(ctx)}
	for _, day := range t.GetDays() {
		t.Requests += day.GetRequests()
	}
	if t.GetRequests() == 0 {
		return t
	}

	t.UniqueVisitors = r.number(ctx, &pb.ChartQuery{Kind: _ingress,
		Metric: _distinct, Field: httppb.IngressEvent_ClientIp})
	t.ClientErrors = r.count(ctx, _ingress, statusClass(400)...)
	t.ServerErrors = r.count(ctx, _ingress, statusClass(500)...)
	t.ResponseBytes = r.number(ctx, &pb.ChartQuery{Kind: _ingress,
		Metric: _sum, Field: httppb.IngressEvent_ResponseBytes})
	t.TopHosts = r.top(ctx, _ingress, httppb.IngressEvent_Host)
	t.TopCountries = r.top(ctx, _ingress, httppb.IngressEvent_Country)
	setTrafficShares(t)

	return t
}

// security reads no more of the kinds without an event.
func (r *recapReader) security(ctx context.Context) *pb.RecapSecurity {
	s := &pb.RecapSecurity{
		SecruleEvents:      r.count(ctx, _secRule),
		SecratelimitEvents: r.count(ctx, _rateLimit),
		SecrulesetEvents:   r.count(ctx, _ruleset),
	}
	s.Blocked = s.GetSecratelimitEvents()

	var ips, limitIps, rulesetIps []*pb.FieldValue
	if s.GetSecruleEvents() > 0 {
		s.Blocked += r.count(ctx, _secRule, equals(secpb.SecRuleEvent_Action,
			int32(secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK)))
		s.TopSecrules = r.top(ctx, _secRule,
			secpb.SecRuleEvent_MatchedSecruleIds)
		ips = r.top(ctx, _secRule, secpb.SecRuleEvent_RequestIp)
	}
	if s.GetSecratelimitEvents() > 0 {
		limitIps = r.top(ctx, _rateLimit, secpb.SecRuleEvent_RequestIp)
	}
	if s.GetSecrulesetEvents() > 0 {
		s.Blocked += r.count(ctx, _ruleset,
			equals(secpb.SecRulesetEvent_Behavior,
				int32(secpb.RuleBehavior_RULE_BEHAVIOR_DENY)))
		s.TopRulesetRules = r.top(ctx, _ruleset,
			secpb.SecRulesetEvent_MatchedRuleIds)
		rulesetIps = r.top(ctx, _ruleset, secpb.SecRulesetEvent_RequestIp)
	}
	s.TopIps = mergeTops(ips, limitIps, rulesetIps)
	setSecurityShares(s)

	return s
}

func (r *recapReader) delivery(ctx context.Context) *pb.RecapDelivery {
	cache := r.totals(ctx, _cdnRule, deliveryrulepb.CDNRuleEvent_CacheStatus)
	rooms := r.totals(ctx, _waiting, deliveryrulepb.WaitingRoomEvent_Outcome)
	d := &pb.RecapDelivery{
		CacheHits: cache[int32(
			deliveryrulepb.CacheStatus_CACHE_STATUS_HIT)],
		CacheMisses: cache[int32(
			deliveryrulepb.CacheStatus_CACHE_STATUS_MISS)],
		CacheBypasses: cache[int32(
			deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS)],
		OriginRequests: r.count(ctx, _egress),
		WaitingroomAdmitted: rooms[int32(
			deliveryrulepb.WaitingRoomOutcome_WAITING_ROOM_OUTCOME_ADMITTED)],
		WaitingroomQueued: rooms[int32(
			deliveryrulepb.WaitingRoomOutcome_WAITING_ROOM_OUTCOME_QUEUED)],
	}
	if d.GetOriginRequests() > 0 {
		d.OriginAvgMicros = r.latency(ctx, _avg)
		d.OriginP95Micros = r.latency(ctx, _p95)
	}

	return d
}

// latency the metric of the latency of the origins.
func (r *recapReader) latency(ctx context.Context,
	metric pb.ChartMetric) int64 {
	return r.number(ctx, &pb.ChartQuery{Kind: _egress, Metric: metric,
		Field: httppb.EgressEvent_LatencyMicros})
}

// count the events of kind matching filters.
func (r *recapReader) count(ctx context.Context, kind pb.EventKind,
	filters ...string) int64 {
	return r.number(ctx, &pb.ChartQuery{
		Kind: kind, Metric: _count, Filters: filters})
}

// number the value of q, which has no group.
func (r *recapReader) number(ctx context.Context, q *pb.ChartQuery) int64 {
	for _, series := range r.series(ctx, q, false) {
		return pointTotal(series)
	}

	return 0
}

// top the most frequent values of field, the empty one left out.
func (r *recapReader) top(ctx context.Context, kind pb.EventKind,
	field string) []*pb.FieldValue {
	var values []*pb.FieldValue
	for _, series := range r.series(ctx, &pb.ChartQuery{Kind: kind,
		Metric: _count, GroupBy: field, Limit: _recapTop}, false) {
		if !series.GetOther() && series.GetKey() != "" {
			values = append(values, &pb.FieldValue{
				Value: series.GetKey(), Total: pointTotal(series)})
		}
	}

	return values
}

// totals the events per value of the enum field.
func (r *recapReader) totals(ctx context.Context, kind pb.EventKind,
	field string) map[int32]int64 {
	totals := make(map[int32]int64)
	for _, value := range r.top(ctx, kind, field) {
		n, err := strconv.ParseInt(value.GetValue(), 10, 32)
		if err == nil {
			totals[int32(n)] = value.GetTotal()
		}
	}

	return totals
}

// days the requests of each day of the month.
func (r *recapReader) days(ctx context.Context) []*pb.RecapDay {
	var days []*pb.RecapDay
	for _, series := range r.series(ctx,
		&pb.ChartQuery{Kind: _ingress, Metric: _count}, true) {
		for _, point := range series.GetPoints() {
			day := point.GetTime().AsTime().Truncate(24 * time.Hour)
			if n := len(days); n == 0 ||
				!days[n-1].GetDay().AsTime().Equal(day) {
				days = append(days,
					&pb.RecapDay{Day: timestamppb.New(day)})
			}
			days[len(days)-1].Requests += rounded(point.GetValue())
		}
	}

	return days
}

// series the series of q over the month, nil once a read failed.
func (r *recapReader) series(ctx context.Context, q *pb.ChartQuery,
	overTime bool) []*pb.ChartSeries {
	if r.err != nil {
		return nil
	}

	series, err := r.read(ctx, q, overTime)
	if err != nil {
		r.err = fmt.Errorf("%s of %s: %w", q.GetMetric(), q.GetKind(), err)
	}

	return series
}

func (r *recapReader) read(ctx context.Context, q *pb.ChartQuery,
	overTime bool) ([]*pb.ChartSeries, error) {
	reader, err := r.srv.events.Charts(q.GetKind())
	if err != nil {
		return nil, err
	}

	plan, err := reader.ChartCatalog().Plan(q)
	if err != nil {
		return nil, err
	}

	req := chart.NewRequest(plan, r.resourceIds, r.window, overTime)
	rows, err := chartRows(ctx, r.srv.recaps.turns, reader, req)
	if err != nil {
		return nil, err
	}

	return req.Series(rows), nil
}

// statusClass the filters of the statuses from first to first+99.
func statusClass(first int) []string {
	return []string{
		fmt.Sprintf("%s|gte:%d", httppb.IngressEvent_Status, first),
		fmt.Sprintf("%s|lte:%d", httppb.IngressEvent_Status, first+99),
	}
}

// equals the filter of the events whose enum field is value.
func equals(field string, value int32) string {
	return fmt.Sprintf("%s:%d", field, value)
}

// pointTotal the value of a series not over time.
func pointTotal(series *pb.ChartSeries) int64 {
	var total int64
	for _, point := range series.GetPoints() {
		total += rounded(point.GetValue())
	}

	return total
}

func rounded(v float64) int64 {
	return int64(math.Round(v))
}
