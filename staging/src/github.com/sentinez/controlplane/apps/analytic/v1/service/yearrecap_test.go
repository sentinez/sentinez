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
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type (
	secRuleEvent     = secpb.SecRuleEvent
	secRulesetEvent  = secpb.SecRulesetEvent
	cdnRuleEvent     = deliveryrulepb.CDNRuleEvent
	waitingRoomEvent = deliveryrulepb.WaitingRoomEvent
)

// monthSummary n in every number added, one top host of its own.
func monthSummary(n int64, host string) *pb.RecapSummary {
	return &pb.RecapSummary{
		Traffic: &pb.RecapTraffic{Requests: n, UniqueVisitors: n,
			ClientErrors: n, ServerErrors: n, ResponseBytes: n,
			TopHosts: []*pb.FieldValue{{Value: host, Total: n}},
			Days:     []*pb.RecapDay{{Requests: n}}},
		Security: &pb.RecapSecurity{SecruleEvents: n, Blocked: n},
		Delivery: &pb.RecapDelivery{CacheHits: n, OriginRequests: n,
			OriginAvgMicros: n * 10, OriginP95Micros: n * 100},
	}
}

func TestYearRecap(t *testing.T) {
	got := yearRecap(2025, []*pb.Recap{
		recapIn("rcp_3", _ownTenant, dayOf(2025, time.March, 1),
			monthSummary(300, "b.com")),
		recapIn("rcp_1", _ownTenant, dayOf(2025, time.January, 1),
			monthSummary(100, "a.com")),
	})

	require.Len(t, got.GetMonths(), 2)
	assert.Equal(t, "rcp_1", got.GetMonths()[0].GetId())
	assert.EqualValues(t, 300, got.GetMonths()[1].GetBlocked())
	assert.Equal(t, []int32{2, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		got.GetMissingMonths())
	assert.EqualValues(t, 200, got.GetAvgUniqueVisitors())

	traffic := got.GetSummary().GetTraffic()
	assert.EqualValues(t, 400, traffic.GetRequests())
	assert.Zero(t, traffic.GetUniqueVisitors(), "months can not be added")
	assert.Empty(t, traffic.GetDays())
	require.Len(t, traffic.GetTopHosts(), 2)
	assert.Equal(t, "b.com", traffic.GetTopHosts()[0].GetValue())
	assert.InDelta(t, 0.75, traffic.GetTopHosts()[0].GetShare(), 1e-9)

	delivery := got.GetSummary().GetDelivery()
	// (100*1000 + 300*3000) / 400
	assert.EqualValues(t, 2500, delivery.GetOriginAvgMicros())
	assert.EqualValues(t, 30000, delivery.GetOriginP95Micros())
}

func TestYearRecapFull(t *testing.T) {
	months := make([]*pb.Recap, 0, 12)
	for m := time.January; m <= time.December; m++ {
		// a month without traffic counts for nothing in the latency
		months = append(months, recapIn(fmt.Sprintf("rcp_%d", m),
			_ownTenant, dayOf(2025, m, 1), monthSummary(0, "a.com")))
	}

	got := yearRecap(2025, months)

	assert.Len(t, got.GetMonths(), 12)
	assert.Empty(t, got.GetMissingMonths())
	assert.Zero(t, got.GetSummary().GetDelivery().GetOriginAvgMicros())
}

func TestMergeTopsLimit(t *testing.T) {
	var a, b []*pb.FieldValue
	for i := range int64(_recapTop) {
		a = append(a, &pb.FieldValue{Value: fmt.Sprint("a", i), Total: i})
		b = append(b, &pb.FieldValue{Value: fmt.Sprint("b", i), Total: i})
	}

	got := mergeTops(a, b)

	require.Len(t, got, _recapTop)
	assert.Equal(t, "a9", got[0].GetValue())
	assert.Equal(t, "b9", got[1].GetValue())
	assert.Zero(t, a[0].GetTotal(), "the tops given are left as they are")
}

func TestGetYearRecap(t *testing.T) {
	repo := &recaps{stored: []*pb.Recap{
		recapIn("rcp_1", _ownTenant, dayOf(2025, time.May, 1), nil),
		recapIn("rcp_2", _ownTenant, dayOf(2026, time.May, 1), nil),
	}}
	tests := []struct {
		name       string
		giveTenant string
		giveYear   int32
		want       codes.Code
	}{
		{"over", _ownTenant, 2025, codes.OK},
		{"not over", _ownTenant, 2026, codes.NotFound},
		{"no month", _ownTenant, 2024, codes.NotFound},
		{"another tenant", _otherTenant, 2025, codes.NotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newRecaps(t, repo, nil, _recapNow).GetYearRecap(
				authz.WithMethod(headerstest.User(t.Context(), _dashUser),
					pb.GetAnalyticServiceGetYearRecap()),
				&pb.GetYearRecapRequest{
					TenantId: tt.giveTenant, Year: tt.giveYear})

			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}
