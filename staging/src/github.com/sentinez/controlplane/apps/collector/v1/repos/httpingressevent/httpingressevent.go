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
// consumed from kafka (topic.EventHTTPIngress): one per request of the
// edge.
package httpingresseventrepo

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventhist"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/schema"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
)

// _spec the reader of the events: their histogram is split by status.
var _spec = eventreader.Spec[httppb.IngressEvent]{
	Table: schema.EventTable(
		schema.AnalyticHttpIngressEvent(), httppb.IngressEvent_Timestamp),
	Key:     httppb.IngressEvent_Status,
	Counted: httppb.IngressEvent_ClientIp,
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
	eventsql.Column(httppb.IngressEvent_Fingerprint),
	eventsql.Column(httppb.IngressEvent_ResponseContentType),
	eventsql.Column(httppb.IngressEvent_TlsGroup),
}

// _measures the numbers of the requests the charts aggregate: the time the
// edge took to serve them, with percentiles, and their sizes.
var _measures = []chartquery.Measure{
	{
		Field: eventsql.TypedColumn(
			httppb.IngressEvent_DurationMicros, dbx.Int8),
		Unit:    analyticpb.ChartUnit_CHART_UNIT_MICROSECONDS,
		Buckets: chartquery.LatencyBounds,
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

// _rollups the views the charts read. The fingerprint and the response
// content type are in none, their charts scan the events: their views, with
// the user agent that tells a bot, have nearly a row per event. So would one
// of the client ip: the views counting it serve its charts, but those of a
// measure or with another field.
var _rollups = []chartquery.Rollup{
	{Name: "traffic", Fields: []string{
		httppb.IngressEvent_Method,
		httppb.IngressEvent_Country,
		httppb.IngressEvent_Protocol,
	}},
	{Name: "host", Fields: []string{httppb.IngressEvent_Host}},
	{Name: "path", Fields: []string{httppb.IngressEvent_Path}},
	{Name: "agent", Fields: []string{httppb.IngressEvent_UserAgent}},
	{Name: "tls", Fields: []string{
		httppb.IngressEvent_TlsGroup,
		httppb.IngressEvent_Protocol,
	}},
}

type HttpIngressEvent struct {
	*eventreader.Reader[httppb.IngressEvent]

	visitors *eventhist.Values
}

// New returns the repo of the table.AnalyticHttpIngressEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	engine es.Engine) (*HttpIngressEvent, error) {
	reader, err := eventreader.New(ctx, engine, _spec)
	if err != nil {
		return nil, err
	}

	return &HttpIngressEvent{Reader: reader, visitors: reader.Counted()}, nil
}

func (r *HttpIngressEvent) UniqueVisitors(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	return r.visitors.Distinct(ctx, filter)
}

func (r *HttpIngressEvent) Visitors(ctx context.Context,
	filter *histogram.Filter, limit uint64) (*collectorrepos.Visitors, error) {
	points, total, err := r.visitors.Top(ctx, filter, limit)
	if err != nil {
		return nil, err
	}

	return &collectorrepos.Visitors{Points: points, Total: total}, nil
}
