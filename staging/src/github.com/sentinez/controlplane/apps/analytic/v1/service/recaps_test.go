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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szstorage/dbx"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// _recapNow the time the recaps of May 2026 are made at.
var _recapNow = time.Date(2026, time.June, 1, 3, 0, 0, 0, time.UTC)

func dayOf(year int, m time.Month, day int) time.Time {
	return time.Date(year, m, day, 0, 0, 0, 0, time.UTC)
}

func TestRecapMonth(t *testing.T) {
	tests := []struct {
		name      string
		give      time.Time
		wantStart time.Time
		wantEnd   time.Time
		wantOk    bool
	}{
		{"31 days", _recapNow,
			dayOf(2026, time.May, 1), dayOf(2026, time.June, 1), true},
		{"30 days", dayOf(2026, time.May, 2),
			dayOf(2026, time.April, 1), dayOf(2026, time.May, 1), true},
		{"28 days", dayOf(2026, time.March, 2),
			dayOf(2026, time.February, 1), dayOf(2026, time.March, 1), true},
		{"29 days", dayOf(2028, time.March, 2),
			dayOf(2028, time.February, 1), dayOf(2028, time.March, 1), true},
		{"new year", dayOf(2027, time.January, 2),
			dayOf(2026, time.December, 1), dayOf(2027, time.January, 1), true},
		{"another zone", _recapNow.In(time.FixedZone("west", -10*3600)),
			dayOf(2026, time.May, 1), dayOf(2026, time.June, 1), true},
		{"too early", dayOf(2026, time.June, 1).Add(_recapDelay - 1),
			dayOf(2026, time.May, 1), dayOf(2026, time.June, 1), false},
		{"events gone", dayOf(2026, time.June, 5).Add(1),
			dayOf(2026, time.May, 1), dayOf(2026, time.June, 1), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := recapMonth(tt.give)

			assert.Equal(t, tt.wantOk, ok)
			assert.Equal(t, tt.wantStart, got.start)
			assert.Equal(t, tt.wantEnd, got.end)
		})
	}
}

// recapEvents a table of events of every kind: its charts are of values, by
// "metric field group filters"; it fails for the resource _brokenRsrc.
type recapEvents struct {
	analyticrepos.IngressReader
	values map[string][]*chart.Row
}

const _brokenRsrc = "rsrc_broken"

func (recapEvents) ChartCatalog() chart.Catalog {
	text := []string{"client_ip", "host", "country", "request_ip"}
	catalog := chart.Catalog{Measures: []chart.Measure{
		{Name: "response_bytes"},
		{Name: "latency_micros", Percentiles: true},
	}}
	for _, name := range text {
		catalog.Dimensions = append(catalog.Dimensions,
			eventfilter.Field{Name: name})
	}
	for _, name := range []string{"status", "action", "behavior",
		"cache_status", "outcome"} {
		catalog.Dimensions = append(catalog.Dimensions,
			eventfilter.Field{Name: name, Type: dbx.Int4})
	}

	return catalogWithRules(catalog)
}

func catalogWithRules(catalog chart.Catalog) chart.Catalog {
	catalog.Dimensions = append(catalog.Dimensions,
		eventfilter.Field{Name: "matched_secrule_ids", Type: dbx.TextArr},
		eventfilter.Field{Name: "matched_rule_ids", Type: dbx.IntArr})

	return catalog
}

// chartKey names the chart of req in recapEvents.values.
func chartKey(req *chart.Request) string {
	parts := []string{
		strings.TrimPrefix(req.Plan.Metric.String(), "CHART_METRIC_")}
	for _, part := range []string{req.Plan.Field, req.Plan.GroupBy} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	for _, m := range req.Plan.Matches {
		parts = append(parts, m.Field+string(m.Op)+"="+m.Value)
	}
	if req.OverTime {
		parts = append(parts, "daily")
	}

	return strings.Join(parts, " ")
}

func (e recapEvents) ChartRows(_ context.Context,
	req *chart.Request) (*chart.Rows, error) {
	if req.Events.ResourceIds[0] == _brokenRsrc {
		return nil, errors.New("broken")
	}

	rows := &chart.Rows{Rows: e.values[chartKey(req)]}
	seen := map[string]bool{}
	for _, row := range rows.Rows {
		if row.Key != nil && !seen[*row.Key] {
			seen[*row.Key] = true
			rows.Keys = append(rows.Keys, *row.Key)
		}
	}

	return rows, nil
}

func rowOf(key string, value float64) *chart.Row {
	return &chart.Row{Key: &key, Value: &value}
}

func rowAt(at time.Time, value float64) *chart.Row {
	row := rowOf("", value)
	row.Millis = at.UnixMilli()

	return row
}

// egressEvents the EgressReader of the charts of recapEvents.
type egressEvents struct {
	analyticrepos.EgressReader
	events recapEvents
}

func (e egressEvents) ChartCatalog() chart.Catalog {
	return e.events.ChartCatalog()
}

func (e egressEvents) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	return e.events.ChartRows(ctx, req)
}

// kindEvents the Reader of the events T of the charts of recapEvents.
type kindEvents[T any] struct {
	analyticrepos.Reader[T]
	events recapEvents
}

func (e kindEvents[T]) ChartCatalog() chart.Catalog {
	return e.events.ChartCatalog()
}

func (e kindEvents[T]) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	return e.events.ChartRows(ctx, req)
}

func kindOfRows[T any](values map[string][]*chart.Row,
) analyticrepos.Reader[T] {
	return kindEvents[T]{events: recapEvents{values: values}}
}

func single(value float64) []*chart.Row {
	return []*chart.Row{rowOf("", value)}
}

// recapEventsOfMay the events of a month, a table per kind.
func recapEventsOfMay() *analyticrepos.Events {
	may := dayOf(2026, time.May, 1)
	events := &analyticrepos.Events{
		HttpIngress: recapEvents{values: map[string][]*chart.Row{
			"COUNT":                             single(1000),
			"COUNT_DISTINCT client_ip":          single(70),
			"COUNT statusgte=400 statuslte=499": single(30),
			"COUNT statusgte=500 statuslte=599": single(10),
			"SUM response_bytes":                single(5000),
			"COUNT host": {rowOf("a.com", 900), rowOf("", 60),
				{Value: new(float64)}},
			"COUNT country": {rowOf("VN", 500)},
			"COUNT daily": {rowAt(may, 100),
				rowAt(may.Add(12*time.Hour), 200),
				rowAt(may.AddDate(0, 0, 30), 700)},
		}},
		HttpEgress: egressEvents{events: recapEvents{
			values: map[string][]*chart.Row{
				"COUNT":              single(400),
				"AVG latency_micros": single(1500.4),
				"P95 latency_micros": single(9000),
			}}},
	}
	setRuleEvents(events)

	return events
}

func setRuleEvents(events *analyticrepos.Events) {
	events.SecRule = kindOfRows[secRuleEvent](map[string][]*chart.Row{
		"COUNT": single(50), "COUNT action=1": single(20),
		"COUNT request_ip": {
			rowOf("1.1.1.1", 30), rowOf("2.2.2.2", 20)},
		"COUNT matched_secrule_ids": {rowOf("srule_1", 25)},
	})
	events.SecRateLimit = kindOfRows[secRuleEvent](map[string][]*chart.Row{
		"COUNT": single(5), "COUNT request_ip": {rowOf("2.2.2.2", 15)},
	})
	events.SecRuleset = kindOfRows[secRulesetEvent](map[string][]*chart.Row{
		"COUNT": single(45), "COUNT behavior=1": single(7),
		"COUNT matched_rule_ids": {rowOf("942100", 9)},
	})
	events.CDNRule = kindOfRows[cdnRuleEvent](map[string][]*chart.Row{
		"COUNT cache_status": {rowOf("1", 80), rowOf("2", 15), rowOf("3", 5)},
	})
	events.WaitingRoom = kindOfRows[waitingRoomEvent](
		map[string][]*chart.Row{
			"COUNT outcome": {rowOf("2", 3), rowOf("1", 2)},
		})
}

// recaps keeps the recaps, one per tenant and month.
type recaps struct {
	stored []*pb.Recap
	// raced makes Create find the recap of another replica.
	raced bool
}

func (r *recaps) Create(_ context.Context,
	model *pb.Recap) (*pb.Recap, error) {
	if r.raced {
		return nil, szerror.ErrAlreadyExists
	}
	model.Id = "rcp_" + model.GetTenantId()
	r.stored = append(r.stored, model)

	return model, nil
}

func (r *recaps) Get(_ context.Context, id string) (*pb.Recap, error) {
	for _, recap := range r.stored {
		if recap.GetId() == id {
			return recap, nil
		}
	}

	return nil, szerror.ErrNotFound
}

func (r *recaps) GetByPeriod(_ context.Context, tenantId string,
	start time.Time) (*pb.Recap, error) {
	for _, recap := range r.stored {
		if recap.GetTenantId() == tenantId &&
			recap.GetPeriodStart().AsTime().Equal(start) {
			return recap, nil
		}
	}

	return nil, szerror.ErrNotFound
}

func (r *recaps) Recapped(ctx context.Context, tenantIds []string,
	start time.Time) ([]string, error) {
	var recapped []string
	for _, id := range tenantIds {
		if _, err := r.GetByPeriod(ctx, id, start); err == nil {
			recapped = append(recapped, id)
		}
	}

	return recapped, nil
}

func (r *recaps) List(_ context.Context, req *pb.ListRecapsRequest,
) ([]*pb.Recap, int64, error) {
	var listed []*pb.Recap
	for _, recap := range r.stored {
		if recap.GetTenantId() == req.GetTenantIds()[0] && int32(
			recap.GetPeriodStart().AsTime().Year()) == req.GetYear() {
			listed = append(listed, recap)
		}
	}

	return listed, int64(len(listed)), nil
}

// tenantPages a TenantLister of pages of tenants.
type tenantPages []*platformpb.Tenant

func (p tenantPages) List(_ context.Context,
	req *platformpb.ListTenantRequest,
) (*platformpb.ListTenantResponse, error) {
	size := int(req.GetPage().GetSize())
	from := min((int(req.GetPage().GetIndex())-1)*size, len(p))

	return &platformpb.ListTenantResponse{
		Tenants: p[from:min(from+size, len(p))]}, nil
}

// tenantResources a ResourceLister of the resource of each tenant.
type tenantResources map[string]string

func (r tenantResources) List(_ context.Context,
	req *platformpb.ListResourceRequest,
) (*platformpb.ListResourceResponse, error) {
	resp := &platformpb.ListResourceResponse{}
	for _, tenantId := range req.GetTenantIds() {
		if id, ok := r[tenantId]; ok {
			resp.Resources = append(resp.Resources,
				&platformpb.Resource{Id: id, TenantId: tenantId})
		}
	}

	return resp, nil
}

func tenantOf(id string, created time.Time) *platformpb.Tenant {
	return &platformpb.Tenant{Id: id, Metadata: &typepb.Metadata{
		CreatedAt: timestamppb.New(created)}}
}

// newRecaps a service at now whose caller, _dashUser, is a member of
// _ownTenant.
func newRecaps(t *testing.T, repo *recaps, tenants tenantPages,
	now time.Time) *AnalyticService {
	t.Helper()

	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			resp := &platformpb.ListMemberResponse{}
			if req.GetTenantIds()[0] == _ownTenant {
				resp.Members = []*platformpb.Member{{
					TenantId: _ownTenant,
					Roles:    []typepb.Role{typepb.Role_ROLE_MEMBER}}}
			}

			return resp, nil
		}).Maybe()

	srv := New(nil, nil, nil, recapEventsOfMay(),
		authz.New(members, dashResources(t)),
		NewRecaps(repo, tenants, tenantResources{
			_ownTenant: _ownResource, _otherTenant: _foreignRsrc,
			"tnt_broken": _brokenRsrc, "tnt_new": "rsrc_new",
		}), nil)
	srv.recaps.now = func() time.Time { return now }

	return srv
}

func idsOf(recaps []*pb.Recap) []string {
	ids := make([]string, 0, len(recaps))
	for _, recap := range recaps {
		ids = append(ids, recap.GetTenantId())
	}

	return ids
}

func TestGenerateRecaps(t *testing.T) {
	old := dayOf(2026, time.January, 1)
	tenants := tenantPages{
		tenantOf("tnt_broken", old),
		tenantOf("tnt_empty", old),
		tenantOf("tnt_new", dayOf(2026, time.June, 1)),
		tenantOf(_ownTenant, old),
		tenantOf(_otherTenant, dayOf(2026, time.May, 20)),
	}
	repo := &recaps{}
	srv := newRecaps(t, repo, tenants, _recapNow)
	req := &pb.GenerateRecapsRequest{Page: 1}

	resp, err := srv.GenerateRecaps(t.Context(), req)
	require.NoError(t, err)
	assert.Equal(t, []string{_ownTenant, _otherTenant},
		idsOf(resp.GetRecaps()))
	assert.False(t, resp.GetMore())

	// those stored are not told again
	resp, err = srv.GenerateRecaps(t.Context(), req)
	require.NoError(t, err)
	assert.Empty(t, resp.GetRecaps())
	assert.Len(t, repo.stored, 2)
}

func TestGenerateRecapsNone(t *testing.T) {
	tenants := tenantPages{tenantOf(_ownTenant, dayOf(2026, time.May, 1))}
	tests := []struct {
		name     string
		giveRepo *recaps
		giveNow  time.Time
	}{
		{"another replica", &recaps{raced: true}, _recapNow},
		{"too early", &recaps{}, _recapNow.Add(-_recapDelay)},
		{"events gone", &recaps{}, _recapNow.AddDate(0, 0, 20)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := newRecaps(t, tt.giveRepo, tenants, tt.giveNow).
				GenerateRecaps(t.Context(),
					&pb.GenerateRecapsRequest{Page: 1})

			require.NoError(t, err)
			assert.Empty(t, resp.GetRecaps())
			assert.Empty(t, tt.giveRepo.stored)
		})
	}
}

func TestGenerateRecapsPages(t *testing.T) {
	tenants := make(tenantPages, _recapTenants+1)
	for i := range tenants {
		tenants[i] = tenantOf("tnt_empty", dayOf(2026, time.January, 1))
	}
	srv := newRecaps(t, &recaps{}, tenants, _recapNow)

	for page, want := range map[int32]bool{1: true, 2: false} {
		resp, err := srv.GenerateRecaps(t.Context(),
			&pb.GenerateRecapsRequest{Page: page})

		require.NoError(t, err)
		assert.Equal(t, want, resp.GetMore(), "page %d", page)
	}
}

func TestRecapSummary(t *testing.T) {
	srv := newRecaps(t, &recaps{}, nil, _recapNow)
	m, ok := recapMonth(_recapNow)
	require.True(t, ok)

	got, err := srv.recapSummary(t.Context(), []string{_ownResource}, m)
	require.NoError(t, err)

	traffic := got.GetTraffic()
	assert.EqualValues(t, 1000, traffic.GetRequests())
	assert.EqualValues(t, 70, traffic.GetUniqueVisitors())
	assert.EqualValues(t, 30, traffic.GetClientErrors())
	assert.EqualValues(t, 10, traffic.GetServerErrors())
	assert.EqualValues(t, 5000, traffic.GetResponseBytes())
	require.Len(t, traffic.GetTopHosts(), 1, "no empty nor other value")
	assert.InDelta(t, 0.9, traffic.GetTopHosts()[0].GetShare(), 1e-9)
	assertDays(t, traffic.GetDays())

	assertSecurity(t, got.GetSecurity())
	delivery := got.GetDelivery()
	assert.EqualValues(t, 80, delivery.GetCacheHits())
	assert.EqualValues(t, 15, delivery.GetCacheMisses())
	assert.EqualValues(t, 5, delivery.GetCacheBypasses())
	assert.EqualValues(t, 400, delivery.GetOriginRequests())
	assert.EqualValues(t, 1500, delivery.GetOriginAvgMicros())
	assert.EqualValues(t, 9000, delivery.GetOriginP95Micros())
	assert.EqualValues(t, 2, delivery.GetWaitingroomAdmitted())
	assert.EqualValues(t, 3, delivery.GetWaitingroomQueued())
}

func assertDays(t *testing.T, days []*pb.RecapDay) {
	t.Helper()

	require.Len(t, days, 31)
	assert.Equal(t, dayOf(2026, time.May, 1), days[0].GetDay().AsTime())
	assert.EqualValues(t, 300, days[0].GetRequests())
	assert.Zero(t, days[1].GetRequests())
	assert.EqualValues(t, 700, days[30].GetRequests())
}

func assertSecurity(t *testing.T, s *pb.RecapSecurity) {
	t.Helper()

	assert.EqualValues(t, 50, s.GetSecruleEvents())
	assert.EqualValues(t, 5, s.GetSecratelimitEvents())
	assert.EqualValues(t, 45, s.GetSecrulesetEvents())
	assert.EqualValues(t, 20+7+5, s.GetBlocked())
	require.Len(t, s.GetTopIps(), 2)
	assert.Equal(t, "2.2.2.2", s.GetTopIps()[0].GetValue())
	assert.EqualValues(t, 35, s.GetTopIps()[0].GetTotal())
	assert.InDelta(t, 0.35, s.GetTopIps()[0].GetShare(), 1e-9)
	assert.Equal(t, "srule_1", s.GetTopSecrules()[0].GetValue())
	assert.Equal(t, "942100", s.GetTopRulesetRules()[0].GetValue())
}

func recapIn(id, tenantId string, start time.Time,
	summary *pb.RecapSummary) *pb.Recap {
	return &pb.Recap{Id: id, TenantId: tenantId,
		PeriodStart: timestamppb.New(start), Summary: summary}
}

func TestGetRecap(t *testing.T) {
	repo := &recaps{stored: []*pb.Recap{
		recapIn("rcp_4", _ownTenant, dayOf(2026, time.April, 1), nil),
		recapIn("rcp_5", _ownTenant, dayOf(2026, time.May, 1), nil),
		recapIn("rcp_x", _otherTenant, dayOf(2026, time.May, 1), nil),
	}}
	tests := []struct {
		name         string
		give         string
		wantCode     codes.Code
		wantPrevious string
	}{
		{"with previous", "rcp_5", codes.OK, "rcp_4"},
		{"first", "rcp_4", codes.OK, ""},
		{"another tenant", "rcp_x", codes.NotFound, ""},
		{"none", "rcp_0", codes.NotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := newRecaps(t, repo, nil, _recapNow).GetRecap(
				authz.WithMethod(headerstest.User(t.Context(), _dashUser),
					pb.GetAnalyticServiceGetRecap()),
				&pb.GetRecapRequest{Id: tt.give})

			require.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, tt.wantPrevious, resp.GetPrevious().GetId())
			if err != nil {
				assert.NotContains(t, err.Error(), _otherTenant)
			}
		})
	}
}
