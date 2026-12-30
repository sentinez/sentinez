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
	"testing"
	"time"

	"github.com/sentinez/common/szerror"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	"github.com/sentinez/core/szgrpc/validate"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	_dashUser     = "user_1"
	_ownTenant    = "tnt_1"
	_ownResource  = "rsrc_1" // of _ownTenant
	_ownDash      = "dash_1" // of _ownResource
	_foreignDash  = "dash_2" // of the resource of another tenant
	_foreignRsrc  = "rsrc_2"
	_otherTenant  = "tnt_2"
	_unknownField = "no_such_field"
)

// dashboards keeps the dashboards by id and records what is written.
type dashboards struct {
	analyticrepos.IDashboard
	byId    map[string]*pb.Dashboard
	created []*pb.Dashboard
	updated [][]string
	deleted []string
	listed  []*pb.ListDashboardsRequest
}

func (d *dashboards) Get(_ context.Context,
	id string) (*pb.Dashboard, error) {
	dashboard, ok := d.byId[id]
	if !ok {
		return nil, szerror.ErrNotFound
	}

	return dashboard, nil
}

func (d *dashboards) Create(_ context.Context,
	model *pb.Dashboard) (*pb.Dashboard, error) {
	d.created = append(d.created, model)

	return model, nil
}

func (d *dashboards) Update(_ context.Context, _ *pb.Dashboard,
	paths []string) error {
	d.updated = append(d.updated, paths)

	return nil
}

func (d *dashboards) Delete(_ context.Context, id string) error {
	d.deleted = append(d.deleted, id)

	return nil
}

func (d *dashboards) List(_ context.Context, req *pb.ListDashboardsRequest,
) ([]*pb.Dashboard, int64, error) {
	d.listed = append(d.listed, req)

	return nil, 0, nil
}

// charted an event table without the field _unknownField, whose charts
// fail with err.
type charted struct {
	analyticrepos.EgressReader
	err error
}

func (c charted) ChartCatalog() chart.Catalog {
	return chart.Catalog{
		Dimensions: []eventfilter.Field{{Name: "status"}},
	}
}

func (c charted) ChartRows(context.Context,
	*chart.Request) (*chart.Rows, error) {
	return &chart.Rows{}, c.err
}

// newDashboards a service whose caller, _dashUser, has role in _ownTenant.
func newDashboards(t *testing.T,
	role typepb.Role) (*AnalyticService, *dashboards) {
	t.Helper()

	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			ids := req.GetTenantIds()
			if len(ids) > 0 && ids[0] != _ownTenant {
				return &platformpb.ListMemberResponse{}, nil
			}

			return &platformpb.ListMemberResponse{
				Members: []*platformpb.Member{{UserId: _dashUser,
					TenantId: _ownTenant, Roles: []typepb.Role{role}}},
			}, nil
		}).Maybe()

	repo := &dashboards{byId: map[string]*pb.Dashboard{
		_ownDash:     dashboardOf(_ownDash, _ownResource),
		_foreignDash: dashboardOf(_foreignDash, _foreignRsrc),
	}}
	az := authz.New(members, dashResources(t))

	return New(nil, nil, repo,
		&analyticrepos.Events{HttpEgress: charted{}}, az, nil, nil), repo
}

func dashboardOf(id, resourceId string) *pb.Dashboard {
	return &pb.Dashboard{Id: id, Name: "before",
		Owner: &typepb.Owner{ResourceId: resourceId}}
}

func dashResources(t *testing.T) *resourcemock.MockIResource {
	t.Helper()

	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().Get(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, id string) (*platformpb.Resource, error) {
			tenants := map[string]string{
				_ownResource: _ownTenant, _foreignRsrc: _otherTenant}

			return &platformpb.Resource{Id: id, TenantId: tenants[id]}, nil
		}).Maybe()
	resources.EXPECT().List(mock.Anything, mock.Anything).Return(
		&platformpb.ListResourceResponse{
			Resources: []*platformpb.Resource{{Id: _ownResource}},
		}, nil).Maybe()

	return resources
}

var _dashboardCalls = []struct {
	name string
	call func(*AnalyticService, context.Context, string) error
}{
	{"update", func(s *AnalyticService, c context.Context, id string) error {
		_, err := s.UpdateDashboard(
			authz.WithMethod(c, pb.GetAnalyticServiceUpdateDashboard()),
			&pb.UpdateDashboardRequest{Id: id, Name: "after"})
		return err
	}},
	{"delete", func(s *AnalyticService, c context.Context, id string) error {
		_, err := s.DeleteDashboard(
			authz.WithMethod(c, pb.GetAnalyticServiceDeleteDashboard()),
			&pb.DeleteDashboardRequest{Id: id})
		return err
	}},
}

func TestDashboardWrites(t *testing.T) {
	const associate, member = typepb.Role_ROLE_ASSOCIATE,
		typepb.Role_ROLE_MEMBER

	tests := []struct {
		name     string
		giveRole typepb.Role
		giveId   string
		want     codes.Code
	}{
		{"member", member, _ownDash, codes.OK},
		{"associate", associate, _ownDash, codes.PermissionDenied},
		{"another tenant", member, _foreignDash, codes.NotFound},
		{"none", member, "dash_0", codes.NotFound},
	}

	for _, call := range _dashboardCalls {
		for _, tt := range tests {
			t.Run(call.name+" "+tt.name, func(t *testing.T) {
				svc, _ := newDashboards(t, tt.giveRole)

				err := call.call(svc,
					headerstest.User(t.Context(), _dashUser), tt.giveId)

				assert.Equal(t, tt.want, status.Code(err))
			})
		}
	}
}

func TestGetDashboard(t *testing.T) {
	tests := []struct {
		name string
		give string
		want codes.Code
	}{
		{"own", _ownDash, codes.OK},
		{"another tenant", _foreignDash, codes.NotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newDashboards(t, typepb.Role_ROLE_MEMBER)

			_, err := svc.GetDashboard(
				authz.WithMethod(headerstest.User(t.Context(), _dashUser),
					pb.GetAnalyticServiceGetDashboard()),
				&pb.GetDashboardRequest{Id: tt.give})

			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}

func TestCreateDashboardOwner(t *testing.T) {
	svc, repo := newDashboards(t, typepb.Role_ROLE_LEADER)
	ctx := authz.WithMethod(headerstest.User(t.Context(), _dashUser),
		pb.GetAnalyticServiceCreateDashboard())

	_, err := svc.CreateDashboard(ctx, &pb.CreateDashboardRequest{
		ResourceId: _ownResource, Name: "mine"})
	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	assert.Equal(t, _ownTenant, repo.created[0].GetOwner().GetTenantId())

	_, err = svc.CreateDashboard(ctx, &pb.CreateDashboardRequest{
		ResourceId: _foreignRsrc, Name: "theirs"})
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestListDashboardsScoped(t *testing.T) {
	svc, repo := newDashboards(t, typepb.Role_ROLE_MEMBER)

	_, err := svc.ListDashboards(
		authz.WithMethod(headerstest.User(t.Context(), _dashUser),
			pb.GetAnalyticServiceListDashboards()),
		&pb.ListDashboardsRequest{})

	require.NoError(t, err)
	require.Len(t, repo.listed, 1)
	assert.Equal(t, []string{_ownResource}, repo.listed[0].GetResourceIds())
}

// panelOf a panel of id and typ.
func panelOf(id string, typ pb.ChartType) *pb.ChartPanel {
	return &pb.ChartPanel{Id: id, Type: typ, Query: &pb.ChartQuery{
		Kind:   pb.EventKind_EVENT_KIND_HTTP_EGRESS,
		Metric: pb.ChartMetric_CHART_METRIC_COUNT,
	}}
}

// rejectedDashboard a dashboard no chart can be drawn of.
type rejectedDashboard struct {
	name     string
	giveName string
	give     []*pb.ChartPanel
}

func rejectedDashboards() []rejectedDashboard {
	const line, stat = pb.ChartType_CHART_TYPE_LINE,
		pb.ChartType_CHART_TYPE_STAT

	split := panelOf("a", stat)
	split.Query.GroupBy = "status"
	unknown := panelOf("a", line)
	unknown.Query.GroupBy = _unknownField
	noKind := panelOf("a", line)
	noKind.Query.Kind = pb.EventKind_EVENT_KIND_UNSPECIFIED

	return []rejectedDashboard{
		{"no name", "", nil},
		{"stat split", "n", []*pb.ChartPanel{split}},
		{"duplicate id", "n", []*pb.ChartPanel{
			panelOf("a", line), panelOf("a", line)}},
		{"unknown field", "n", []*pb.ChartPanel{unknown}},
		{"no kind", "n", []*pb.ChartPanel{noKind}},
	}
}

func TestCheckDashboardRejects(t *testing.T) {
	for _, tt := range rejectedDashboards() {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newDashboards(t, typepb.Role_ROLE_LEADER)

			err := svc.checkDashboard(&pb.Dashboard{Name: tt.giveName,
				Layout: &pb.DashboardLayout{Panels: tt.give}})

			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

func TestQueryChartErrors(t *testing.T) {
	tests := []struct {
		name string
		give error
		want codes.Code
	}{
		{"none", nil, codes.OK},
		{"invalid", chart.ErrInvalid, codes.InvalidArgument},
		{"too long", context.DeadlineExceeded, codes.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newDashboards(t, typepb.Role_ROLE_MEMBER)
			svc.events.HttpEgress = charted{err: tt.give}

			_, err := svc.QueryChart(t.Context(), &pb.QueryChartRequest{
				Query: panelOf("a", 0).GetQuery()})

			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}

// the events are those of whole buckets, over time or not.
func TestChartRequestRange(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 30, 0, time.UTC)

	for _, overTime := range []bool{true, false} {
		got, err := chartRequest(chart.Catalog{}, &pb.QueryChartRequest{
			Query: panelOf("a", 0).GetQuery(), TimeSeries: overTime}, now)

		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 11, 9, 11, 1, 0, 0, time.UTC),
			got.Events.From)
		assert.Equal(t, time.Date(2026, 11, 9, 12, 1, 0, 0, time.UTC),
			got.Events.To)
		assert.Equal(t, time.Minute, got.Window.Bucket())
		assert.Equal(t, overTime, got.OverTime)
	}
}

func TestChartRequestRejectsOldRange(t *testing.T) {
	now := time.Now()

	for _, overTime := range []bool{true, false} {
		_, err := chartRequest(chart.Catalog{}, &pb.QueryChartRequest{
			Query:      panelOf("a", 0).GetQuery(),
			TimeSeries: overTime,
			From:       timestamppb.New(now.AddDate(0, -2, 0)),
		}, now)

		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}

func TestChartRequestRejectsUnknownResolution(t *testing.T) {
	_, err := chartRequest(chart.Catalog{}, &pb.QueryChartRequest{
		Query: panelOf("a", 0).GetQuery(), TimeSeries: true, Resolution: 99,
	}, time.Now())

	assert.ErrorIs(t, err, chart.ErrInvalid)
}

// a finer interval splits the buckets of the resolution, over its range.
func TestChartRequestRefinesInterval(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 30, 0, time.UTC)

	got, err := chartRequest(chart.Catalog{}, &pb.QueryChartRequest{
		Query: panelOf("a", 0).GetQuery(), TimeSeries: true,
		Resolution: typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS,
		Interval:   typepb.HistogramInterval_HISTOGRAM_INTERVAL_5_MINUTES,
	}, now)

	require.NoError(t, err)
	assert.Equal(t, 5*time.Minute, got.Window.Bucket())
	assert.Equal(t, 288, got.Window.Count())
	assert.Equal(t, got.Window.From, got.Events.From)
}

func TestChartRequestRejectsCoarserInterval(t *testing.T) {
	_, err := chartRequest(chart.Catalog{}, &pb.QueryChartRequest{
		Query: panelOf("a", 0).GetQuery(), TimeSeries: true,
		Resolution: typepb.HistogramResolution_HISTOGRAM_RESOLUTION_1_HOUR,
		Interval:   typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_HOUR,
	}, time.Now())

	assert.ErrorIs(t, err, chart.ErrInvalid)
}

// layoutOf a layout of n panels of width.
func layoutOf(n int, width int32) *pb.DashboardLayout {
	layout := &pb.DashboardLayout{}
	for range n {
		panel := panelOf("a", pb.ChartType_CHART_TYPE_LINE)
		panel.Width = width
		layout.Panels = append(layout.Panels, panel)
	}

	return layout
}

// TestDashboardRequestRules: the buf.validate rules accept what the console
// sends and refuse what is out of bounds.
func TestDashboardRequestRules(t *testing.T) {
	query := panelOf("a", pb.ChartType_CHART_TYPE_LINE).GetQuery()
	tests := []struct {
		name string
		give proto.Message
		want codes.Code
	}{
		{"create", &pb.CreateDashboardRequest{ResourceId: _ownResource,
			Name: "n", Layout: layoutOf(24, 6)}, codes.OK},
		{"too many", &pb.UpdateDashboardRequest{Id: _ownDash,
			Layout: layoutOf(25, 6)}, codes.InvalidArgument},
		{"too wide", &pb.UpdateDashboardRequest{Id: _ownDash,
			Layout: layoutOf(1, 13)}, codes.InvalidArgument},
		{"query", &pb.QueryChartRequest{Query: query,
			ResourceIds: []string{_ownResource}}, codes.OK},
		{"no resource", &pb.QueryChartRequest{Query: query},
			codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, status.Code(validate.Message(tt.give)))
		})
	}
}
