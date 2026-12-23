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
	"slices"
	"time"

	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/pkg/szerror"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// GetYearRecap implements pb.AnalyticServiceServer: the events of the year
// are gone, it adds the recaps of its months.
func (srv *AnalyticService) GetYearRecap(ctx context.Context,
	req *pb.GetYearRecapRequest) (*pb.GetYearRecapResponse, error) {
	err := srv.authz.RequireTenant(ctx, req.GetTenantId(), authz.Read)
	if err != nil {
		return nil, err
	}

	if srv.recaps.now().UTC().Year() <= int(req.GetYear()) {
		return nil, szerror.StatusNotFoundF(
			"the year %d is not over", req.GetYear())
	}

	months, _, err := srv.recaps.repo.List(ctx, &pb.ListRecapsRequest{
		TenantIds: []string{req.GetTenantId()}, Year: req.GetYear()})
	if err != nil {
		return nil, err
	}
	if len(months) == 0 {
		return nil, szerror.StatusNotFoundF(
			"no recap of the year %d", req.GetYear())
	}

	return &pb.GetYearRecapResponse{
		Recap: yearRecap(req.GetYear(), months)}, nil
}

// yearRecap the recap of year made of those of its months, in any order.
func yearRecap(year int32, recaps []*pb.Recap) *pb.YearRecap {
	recaps = slices.SortedFunc(slices.Values(recaps),
		func(a, b *pb.Recap) int {
			return a.GetPeriodStart().AsTime().Compare(
				b.GetPeriodStart().AsTime())
		})

	y := &pb.YearRecap{Year: year}
	summaries := make([]*pb.RecapSummary, 0, len(recaps))
	found := make(map[time.Month]bool, len(recaps))
	for _, recap := range recaps {
		found[recap.GetPeriodStart().AsTime().Month()] = true
		summaries = append(summaries, recap.GetSummary())
		y.Months = append(y.Months, recapMonthOf(recap))
		y.AvgUniqueVisitors += recap.GetSummary().GetTraffic().
			GetUniqueVisitors()
	}
	if n := int64(len(recaps)); n > 0 {
		y.AvgUniqueVisitors = (y.AvgUniqueVisitors + n/2) / n
	}

	for m := time.January; m <= time.December; m++ {
		if !found[m] {
			y.MissingMonths = append(y.MissingMonths, int32(m))
		}
	}
	y.Summary = addSummaries(summaries)

	return y
}

func recapMonthOf(recap *pb.Recap) *pb.RecapMonth {
	summary := recap.GetSummary()

	return &pb.RecapMonth{
		Id:              recap.GetId(),
		PeriodStart:     recap.GetPeriodStart(),
		Requests:        summary.GetTraffic().GetRequests(),
		UniqueVisitors:  summary.GetTraffic().GetUniqueVisitors(),
		Blocked:         summary.GetSecurity().GetBlocked(),
		OriginP95Micros: summary.GetDelivery().GetOriginP95Micros(),
	}
}

// addSummaries the summary of months together, but what can not be added:
// their distinct visitors and their days.
func addSummaries(months []*pb.RecapSummary) *pb.RecapSummary {
	return &pb.RecapSummary{
		Traffic:  addTraffic(months),
		Security: addSecurity(months),
		Delivery: addDelivery(months),
	}
}

func addTraffic(months []*pb.RecapSummary) *pb.RecapTraffic {
	sum := &pb.RecapTraffic{}
	var hosts, countries [][]*pb.FieldValue
	for _, m := range months {
		t := m.GetTraffic()
		sum.Requests += t.GetRequests()
		sum.ClientErrors += t.GetClientErrors()
		sum.ServerErrors += t.GetServerErrors()
		sum.ResponseBytes += t.GetResponseBytes()
		hosts = append(hosts, t.GetTopHosts())
		countries = append(countries, t.GetTopCountries())
	}
	sum.TopHosts = mergeTops(hosts...)
	sum.TopCountries = mergeTops(countries...)
	setTrafficShares(sum)

	return sum
}

func addSecurity(months []*pb.RecapSummary) *pb.RecapSecurity {
	sum := &pb.RecapSecurity{}
	var ips, secRules, rulesetRules [][]*pb.FieldValue
	for _, m := range months {
		s := m.GetSecurity()
		sum.SecruleEvents += s.GetSecruleEvents()
		sum.SecratelimitEvents += s.GetSecratelimitEvents()
		sum.SecrulesetEvents += s.GetSecrulesetEvents()
		sum.Blocked += s.GetBlocked()
		ips = append(ips, s.GetTopIps())
		secRules = append(secRules, s.GetTopSecrules())
		rulesetRules = append(rulesetRules, s.GetTopRulesetRules())
	}
	sum.TopIps = mergeTops(ips...)
	sum.TopSecrules = mergeTops(secRules...)
	sum.TopRulesetRules = mergeTops(rulesetRules...)
	setSecurityShares(sum)

	return sum
}

// addDelivery the average latency weighs each month by its requests; the
// p95 is that of the slowest one.
func addDelivery(months []*pb.RecapSummary) *pb.RecapDelivery {
	sum := &pb.RecapDelivery{}
	var latency float64
	for _, m := range months {
		d := m.GetDelivery()
		sum.CacheHits += d.GetCacheHits()
		sum.CacheMisses += d.GetCacheMisses()
		sum.CacheBypasses += d.GetCacheBypasses()
		sum.OriginRequests += d.GetOriginRequests()
		sum.WaitingroomAdmitted += d.GetWaitingroomAdmitted()
		sum.WaitingroomQueued += d.GetWaitingroomQueued()
		sum.OriginP95Micros = max(sum.OriginP95Micros,
			d.GetOriginP95Micros())
		latency += float64(d.GetOriginAvgMicros()) *
			float64(d.GetOriginRequests())
	}
	if sum.OriginRequests > 0 {
		sum.OriginAvgMicros = rounded(latency / float64(sum.OriginRequests))
	}

	return sum
}

// mergeTops the _recapTop most frequent values of tops added; their shares
// are left to set.
func mergeTops(tops ...[]*pb.FieldValue) []*pb.FieldValue {
	byValue := make(map[string]*pb.FieldValue)
	var merged []*pb.FieldValue
	for _, top := range tops {
		for _, value := range top {
			sum, ok := byValue[value.GetValue()]
			if !ok {
				sum = &pb.FieldValue{Value: value.GetValue()}
				byValue[value.GetValue()] = sum
				merged = append(merged, sum)
			}
			sum.Total += value.GetTotal()
		}
	}

	slices.SortFunc(merged, func(a, b *pb.FieldValue) int {
		return cmp.Or(cmp.Compare(b.GetTotal(), a.GetTotal()),
			cmp.Compare(a.GetValue(), b.GetValue()))
	})

	return merged[:min(len(merged), _recapTop)]
}

func setTrafficShares(t *pb.RecapTraffic) {
	setShares(t.GetTopHosts(), t.GetRequests())
	setShares(t.GetTopCountries(), t.GetRequests())
}

func setSecurityShares(s *pb.RecapSecurity) {
	setShares(s.GetTopIps(), s.GetSecruleEvents()+
		s.GetSecratelimitEvents()+s.GetSecrulesetEvents())
	setShares(s.GetTopSecrules(), s.GetSecruleEvents())
	setShares(s.GetTopRulesetRules(), s.GetSecrulesetEvents())
}

// setShares the share of each value in total.
func setShares(values []*pb.FieldValue, total int64) {
	for _, value := range values {
		value.Share = shareOf(value.GetTotal(), total)
	}
}
