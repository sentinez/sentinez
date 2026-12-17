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

// Package httpingresseventrepo stores the httppb.IngressEvent records
// consumed from kafka (sztopic.EventHTTPIngress): one per request of the
// edge.
package httpingresseventrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _spec the reader of the events: their histogram is split by status.
var _spec = eventreader.Spec[httppb.IngressEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticHttpIngressEvent(), httppb.IngressEvent_Timestamp),
	Key: httppb.IngressEvent_Status,
	Columns: eventsql.Columns{
		RequestId:   httppb.IngressEvent_Id,
		ResourceId:  httppb.IngressEvent_ResourceId,
		MatchedTime: httppb.IngressEvent_Timestamp,
		Fields:      _fields,
	},
	Measures: _measures,
	Rollups:  _rollups,
	Select:   httppb.IngressEventColumns(),
	Scan:     httppb.ScanIngressEvent[dbx.Rows],
	ScanOne:  httppb.ScanOneIngressEvent[dbx.Row],
	Values:   httppb.IngressEventValues,
	IdColumn: httppb.IngressEvent_Id,
}

// _visitors the requests per client ip: the visitors of a resource.
var _visitors = tshistogram.ValueSpec{
	Source: _spec.Hypertable,
	Column: httppb.IngressEvent_ClientIp,
}

// _fields the fields of the events filters match and top values count,
// in this order.
var _fields = []eventsql.Field{
	eventsql.Column(httppb.IngressEvent_Method),
	eventsql.TypedColumn(httppb.IngressEvent_Status, dbx.Int4),
	eventsql.Column(httppb.IngressEvent_Host),
	eventsql.Column(httppb.IngressEvent_ClientIp),
	eventsql.Column(httppb.IngressEvent_Country),
	eventsql.Column(httppb.IngressEvent_Protocol),
	eventsql.Column(httppb.IngressEvent_Path),
	eventsql.Column(httppb.IngressEvent_UserAgent),
}

// _durationBounds the bounds, in micros, of the buckets the percentiles of
// the duration are read from: 1ms to 10s.
var _durationBounds = []int64{
	1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 250_000, 500_000,
	1_000_000, 2_500_000, 5_000_000, 10_000_000,
}

// _measures the numbers of the requests the charts aggregate: the time the
// edge took to serve them, with percentiles, and their sizes.
var _measures = []chartquery.Measure{
	{
		Field: eventsql.TypedColumn(
			httppb.IngressEvent_DurationMicros, dbx.Int8),
		Unit:    analyticpb.ChartUnit_CHART_UNIT_MICROSECONDS,
		Buckets: _durationBounds,
	},
	{
		Field: eventsql.TypedColumn(
			httppb.IngressEvent_RequestBytes, dbx.Int8),
		Unit: analyticpb.ChartUnit_CHART_UNIT_BYTES,
	},
	{
		Field: eventsql.TypedColumn(
			httppb.IngressEvent_ResponseBytes, dbx.Int8),
		Unit: analyticpb.ChartUnit_CHART_UNIT_BYTES,
	},
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "traffic", Fields: []string{
		httppb.IngressEvent_Method,
		httppb.IngressEvent_Country,
		httppb.IngressEvent_Protocol,
	}},
	{Name: "host", Fields: []string{httppb.IngressEvent_Host}},
	{Name: "ip", Fields: []string{httppb.IngressEvent_ClientIp}},
	{Name: "path", Fields: []string{httppb.IngressEvent_Path}},
	{Name: "agent", Fields: []string{httppb.IngressEvent_UserAgent}},
}

type HttpIngressEvent struct {
	*eventreader.Reader[httppb.IngressEvent]

	visitors *tshistogram.Values
}

// New returns the repo of the sztable.AnalyticHttpIngressEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*HttpIngressEvent, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	visitors, err := tshistogram.NewValues(ctx, appConf, _visitors)
	if err != nil {
		return nil, err
	}

	return &HttpIngressEvent{Reader: reader, visitors: visitors}, nil
}

func (r *HttpIngressEvent) UniqueVisitors(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	return r.visitors.Distinct(ctx, filter)
}

func (r *HttpIngressEvent) Visitors(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	return r.visitors.Points(ctx, filter)
}
