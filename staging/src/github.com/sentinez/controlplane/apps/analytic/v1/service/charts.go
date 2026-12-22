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
	"fmt"
	"time"

	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szerror"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// _chartTimeout how long a chart waits for its turn and is computed:
	// its query is canceled then.
	_chartTimeout = 10 * time.Second
	// _maxCharts the charts, those of the visitors included, computed at
	// once by the process: they share the connections of every other
	// call, and one scanning the events keeps cores of the database busy
	// for seconds.
	_maxCharts = 4
)

// ListChartSources implements pb.AnalyticServiceServer.
func (srv *AnalyticService) ListChartSources(_ context.Context,
	_ *pb.ListChartSourcesRequest) (*pb.ListChartSourcesResponse, error) {
	return &pb.ListChartSourcesResponse{
		Sources: srv.events.ChartSources(),
	}, nil
}

// QueryChart implements pb.AnalyticServiceServer.
func (srv *AnalyticService) QueryChart(ctx context.Context,
	req *pb.QueryChartRequest) (*pb.QueryChartResponse, error) {
	reader, err := srv.events.Charts(req.GetQuery().GetKind())
	if err != nil {
		return nil, err
	}

	request, err := chartRequest(reader.ChartCatalog(), req, time.Now())
	if err != nil {
		return nil, chartError(err)
	}

	rows, err := srv.chartRows(ctx, reader, request)
	if err != nil {
		return nil, chartError(err)
	}

	var interval typepb.HistogramInterval
	if request.OverTime {
		interval = request.Window.Interval
	}

	return &pb.QueryChartResponse{
		Series:    request.Series(rows),
		Unit:      request.Plan.Unit,
		Interval:  interval,
		From:      timestamppb.New(request.Events.From),
		To:        timestamppb.New(request.Events.To),
		Truncated: request.Window.Truncated,
	}, nil
}

// chartRows the rows of req, read in its turn, within _chartTimeout.
func (srv *AnalyticService) chartRows(ctx context.Context,
	reader chart.Reader, req *chart.Request) (*chart.Rows, error) {
	return inTurn(ctx, srv.charts,
		func(ctx context.Context) (*chart.Rows, error) {
			return reader.ChartRows(ctx, req)
		})
}

// checkChart fails unless a chart can be made of q.
func (srv *AnalyticService) checkChart(q *pb.ChartQuery) error {
	reader, err := srv.events.Charts(q.GetKind())
	if err != nil {
		return err
	}

	if _, err = reader.ChartCatalog().Plan(q); err != nil {
		return chartError(err)
	}

	return nil
}

// chartRequest the chart of req at now, of the events in the buckets of its
// resolution, over time or not: the views hold whole buckets. A range older
// than the events are kept is an invalid argument.
func chartRequest(catalog chart.Catalog, req *pb.QueryChartRequest,
	now time.Time) (*chart.Request, error) {
	plan, err := catalog.Plan(req.GetQuery())
	if err != nil {
		return nil, err
	}

	_, window, err := histogramFilter(req, now)
	if err != nil {
		return nil, err
	}
	if window.Count() == 0 {
		return nil, fmt.Errorf("%w: unknown resolution %s",
			chart.ErrInvalid, req.GetResolution())
	}

	window, err = window.Refined(req.GetInterval())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", chart.ErrInvalid, err)
	}

	return chart.NewRequest(plan, req.GetResourceIds(), window,
		req.GetTimeSeries()), nil
}

// chartError err, an invalid argument when the query is not one a chart
// can be made of, a deadline exceeded when it took too long.
func chartError(err error) error {
	switch {
	case errors.Is(err, chart.ErrInvalid):
		return szerror.StatusInvalidArgumentF("%s", err)
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded,
			"the chart took too long: narrow its time range or its filters")
	default:
		return filterError(err)
	}
}
