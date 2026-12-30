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
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	eventsrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/events"
	cdnrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/cdnruleevents"
	egressrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpegressevents"
	ingressrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpingressevent"
	secrulerepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secruleevents"
	secrulesetrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secrulesetevents"
	roomrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/waitingroomevents"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveEvents writes the events of a resource over m, and one before it.
type liveEvents struct {
	t          *testing.T
	resourceId string
	m          month
}

// at the time of the i-th event, and its id.
func (l liveEvents) at(i int) (string, int64) {
	at := l.m.start.Add(time.Duration(i) * 7 * time.Hour)

	return fmt.Sprintf("%s-%d", l.resourceId, i), at.UnixMilli()
}

func (l liveEvents) http(ctx context.Context) {
	engine := tsstore.New(dbxtest.LiveConfig(l.t))
	ingress, err := ingressrepo.New(ctx, engine)
	require.NoError(l.t, err)
	egress, err := egressrepo.New(ctx, engine)
	require.NoError(l.t, err)

	// the event -1 is before the month
	for i := -1; i < 40; i++ {
		id, at := l.at(i)
		require.NoError(l.t, ingress.Create(ctx, &httppb.IngressEvent{
			Id: id, ResourceId: l.resourceId, Timestamp: at,
			Status: []int32{200, 404, 503, 200}[(i+4)%4],
			Host:   "a.com", Country: "VN", ResponseBytes: 100,
			ClientIp: fmt.Sprintf("10.0.0.%d", (i+5)%5)}))
		require.NoError(l.t, egress.Create(ctx, &httppb.EgressEvent{
			Id: id, ResourceId: l.resourceId, Timestamp: at,
			Status: 200, LatencyMicros: 2000}))
	}
}

func (l liveEvents) rules(ctx context.Context) {
	engine := tsstore.New(dbxtest.LiveConfig(l.t))
	secRules, err := secrulerepo.NewSecRules(ctx, engine)
	require.NoError(l.t, err)
	limits, err := secrulerepo.NewSecRateLimits(ctx, engine)
	require.NoError(l.t, err)
	rulesets, err := secrulesetrepo.New(ctx, engine)
	require.NoError(l.t, err)

	for i := range 10 {
		id, at := l.at(i)
		event := &secpb.SecRuleEvent{Id: id, ResourceId: l.resourceId,
			MatchedTime: at, RequestIp: "10.0.0.1",
			MatchedSecruleIds: []string{"srule_1"},
			Action:            secpb.SecurityActionType(1 + i%2)}
		require.NoError(l.t, secRules.Create(ctx, event))
		require.NoError(l.t, limits.Create(ctx, event))
		require.NoError(l.t, rulesets.Create(ctx, &secpb.SecRulesetEvent{
			Id: id, ResourceId: l.resourceId, MatchedTime: at,
			RequestIp: "10.0.0.2", MatchedRuleIds: []int32{942100},
			Behavior: secpb.RuleBehavior(1 + i%2)}))
	}
}

func (l liveEvents) delivery(ctx context.Context) {
	engine := tsstore.New(dbxtest.LiveConfig(l.t))
	cdn, err := cdnrepo.New(ctx, engine)
	require.NoError(l.t, err)
	rooms, err := roomrepo.New(ctx, engine)
	require.NoError(l.t, err)

	for i := range 9 {
		id, at := l.at(i)
		require.NoError(l.t, cdn.Create(ctx, &deliveryrulepb.CDNRuleEvent{
			Id: id, ResourceId: l.resourceId, MatchedTime: at,
			CacheStatus: deliveryrulepb.CacheStatus(1 + i%3)}))
		require.NoError(l.t, rooms.Create(ctx,
			&deliveryrulepb.WaitingRoomEvent{
				Id: id, ResourceId: l.resourceId, MatchedTime: at,
				Outcome: deliveryrulepb.WaitingRoomOutcome(1 + i%2)}))
	}
}

// refreshViews materializes the views of the events of m: those of the past
// written after them are not read in real time. The narrowest are left out:
// slow to refresh over a month, and no recap reads them.
func refreshViews(t *testing.T, m month) {
	t.Helper()

	refreshMatching(t, m, "user_view_name !~ '_(10s|30s|1m)$'")
}

// refreshMatching is refreshViews of the views the SQL where selects.
func refreshMatching(t *testing.T, m month, where string) {
	t.Helper()

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("SZ_TEST_PG_URI"))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close(ctx)) }()

	rows, err := conn.Query(ctx, "SELECT format('%I.%I', user_view_schema,"+
		" user_view_name) FROM _timescaledb_catalog.continuous_agg"+
		" WHERE "+where+
		" ORDER BY mat_hypertable_id") // a view before those made of it
	require.NoError(t, err)
	views, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)

	for _, view := range views {
		refresh := fmt.Sprintf(
			"CALL refresh_continuous_aggregate('%s', %d, %d)", view,
			m.start.AddDate(0, 0, -2).UnixMilli(), m.end.UnixMilli())
		if _, err = conn.Exec(ctx, refresh); err == nil {
			continue
		}
		// the job of the view was refreshing it
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			_, err := conn.Exec(ctx, refresh)
			assert.NoError(c, err)
		}, 10*time.Second, 100*time.Millisecond, view)
	}
}

func TestLiveRecapSummary(t *testing.T) {
	ctx, conf := context.Background(), dbxtest.LiveConfig(t)
	end := time.Now().UTC().Truncate(24 * time.Hour)
	live := liveEvents{t: t, m: month{start: end.AddDate(0, 0, -20), end: end},
		resourceId: fmt.Sprintf("rsrc_%d", time.Now().UnixNano())}
	events, err := eventsrepo.New(ctx, conf)
	require.NoError(t, err)
	live.http(ctx)
	live.rules(ctx)
	live.delivery(ctx)
	refreshViews(t, live.m)

	srv := New(nil, nil, nil, events, nil, NewRecaps(nil, nil, nil), nil)
	got, err := srv.recapSummary(ctx, []string{live.resourceId}, live.m)
	require.NoError(t, err)

	assertLiveTraffic(t, got.GetTraffic())
	security := got.GetSecurity()
	assert.EqualValues(t, 10, security.GetSecruleEvents())
	assert.EqualValues(t, 5+5+10, security.GetBlocked())
	require.Len(t, security.GetTopIps(), 2)
	assert.EqualValues(t, 20, security.GetTopIps()[0].GetTotal())
	assert.Equal(t, "srule_1", security.GetTopSecrules()[0].GetValue())
	assert.Equal(t, "942100", security.GetTopRulesetRules()[0].GetValue())

	delivery := got.GetDelivery()
	assert.EqualValues(t, 3, delivery.GetCacheHits())
	assert.EqualValues(t, 3, delivery.GetCacheMisses())
	assert.EqualValues(t, 3, delivery.GetCacheBypasses())
	assert.EqualValues(t, 40, delivery.GetOriginRequests())
	assert.EqualValues(t, 2000, delivery.GetOriginAvgMicros())
	assert.Positive(t, delivery.GetOriginP95Micros())
	assert.EqualValues(t, 5, delivery.GetWaitingroomAdmitted())
	assert.EqualValues(t, 4, delivery.GetWaitingroomQueued())
}

func assertLiveTraffic(t *testing.T, traffic *pb.RecapTraffic) {
	t.Helper()

	assert.EqualValues(t, 40, traffic.GetRequests())
	assert.EqualValues(t, 5, traffic.GetUniqueVisitors())
	assert.EqualValues(t, 10, traffic.GetClientErrors())
	assert.EqualValues(t, 10, traffic.GetServerErrors())
	assert.EqualValues(t, 4000, traffic.GetResponseBytes())
	assert.Equal(t, "a.com", traffic.GetTopHosts()[0].GetValue())
	assert.Equal(t, "VN", traffic.GetTopCountries()[0].GetValue())

	require.Len(t, traffic.GetDays(), 20)
	var total int64
	for _, day := range traffic.GetDays() {
		total += day.GetRequests()
	}
	assert.EqualValues(t, 40, total)
}
