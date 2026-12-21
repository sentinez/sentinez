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

// Package httpegresseventsrepo stores the httppb.EgressEvent records
// consumed from kafka (topic.EventHTTPEgress): one per request the edge
// proxied to its upstream origin.
package httpegresseventsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/query"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
)

// _spec the reader of the events: their histogram is split by status.
var _spec = eventreader.Spec[httppb.EgressEvent]{
	Table: schema.EventTable(
		schema.AnalyticHttpEgressEvent(), httppb.EgressEvent_Timestamp),
	Key: httppb.EgressEvent_Status,
	Columns: eventsql.Columns{
		RequestId:   httppb.EgressEvent_Id,
		ResourceId:  httppb.EgressEvent_ResourceId,
		MatchedTime: httppb.EgressEvent_Timestamp,
		Fields:      _fields,
	},
	Measures: _measures,
	Rollups:  _rollups,
	Select:   httppb.EgressEventColumns(),
	Scan:     httppb.ScanEgressEvent[dbx.Rows],
	ScanOne:  httppb.ScanOneEgressEvent[dbx.Row],
	Values:   httppb.EgressEventValues,
	IdColumn: httppb.EgressEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order.
var _fields = []eventsql.Field{
	eventsql.Column(httppb.EgressEvent_Upstream),
	eventsql.TypedColumn(httppb.EgressEvent_Status, dbx.Int4),
	eventsql.Column(httppb.EgressEvent_Method),
	eventsql.Column(httppb.EgressEvent_Path),
	eventsql.Column(httppb.EgressEvent_ContentType),
	eventsql.Column(httppb.EgressEvent_Protocol),
}

// _latencyBounds the buckets of latency_micros, 1ms to 10s, the percentiles
// are interpolated in.
var _latencyBounds = []int64{
	1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 250_000, 500_000,
	1_000_000, 2_500_000, 5_000_000, 10_000_000,
}

// _measures the numbers a chart aggregates; the length of a streamed body
// is unknown, negative.
var _measures = []chartquery.Measure{
	{
		Field: eventsql.TypedColumn(
			httppb.EgressEvent_LatencyMicros, dbx.Int8),
		Unit:    analyticpb.ChartUnit_CHART_UNIT_MICROSECONDS,
		Buckets: _latencyBounds,
	},
	{
		Field: eventsql.Expression(
			httppb.EgressEvent_ContentLength, dbx.Int8,
			query.NullIfNegative(httppb.EgressEvent_ContentLength),
		),
		Unit: analyticpb.ChartUnit_CHART_UNIT_BYTES,
	},
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "traffic", Fields: []string{
		httppb.EgressEvent_Upstream,
		httppb.EgressEvent_Method,
		httppb.EgressEvent_Protocol,
	}},
	{Name: "type", Fields: []string{httppb.EgressEvent_ContentType}},
	{Name: "path", Fields: []string{httppb.EgressEvent_Path}},
}

type HttpEgressEvents struct {
	*eventreader.Reader[httppb.EgressEvent]

	latency *latencyReader
}

// New returns the repo of the table.AnalyticHttpEgressEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	engine es.Engine) (*HttpEgressEvents, error) {
	reader, err := eventreader.New(ctx, engine, _spec)
	if err != nil {
		return nil, err
	}

	latency := newLatency(reader.Source(), reader.Dialect(), _spec.Columns)

	return &HttpEgressEvents{Reader: reader, latency: latency}, nil
}

// Latency implements LatencyReader.
func (r *HttpEgressEvents) Latency(ctx context.Context,
	filter *eventfilter.Filter) ([]*analyticpb.UpstreamLatency, error) {
	return r.latency.Latency(ctx, filter)
}
