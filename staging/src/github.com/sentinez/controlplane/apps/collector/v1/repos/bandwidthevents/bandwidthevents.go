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

// Package bandwidtheventsrepo stores the transportpb.BandwidthEvent records
// consumed from kafka (topic.EventNetworkBandwidth): what the connections of
// a resource carried, one per protocol and period of a dataplane.
package bandwidtheventsrepo

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/schema"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
)

// _spec the reader of the events: they are charted, their count means
// nothing.
var _spec = eventreader.Spec[transportpb.BandwidthEvent]{
	Table: schema.EventTable(
		schema.AnalyticBandwidthEvent(),
		transportpb.BandwidthEvent_Timestamp,
	),
	Columns: eventsql.Columns{
		RequestId:   transportpb.BandwidthEvent_Id,
		ResourceId:  transportpb.BandwidthEvent_ResourceId,
		MatchedTime: transportpb.BandwidthEvent_Timestamp,
		Fields:      _fields,
	},
	Measures: _measures,
	Rollups:  _rollups,
	Select:   transportpb.BandwidthEventColumns(),
	Scan:     transportpb.ScanBandwidthEvent[dbx.Rows],
	ScanOne:  transportpb.ScanOneBandwidthEvent[dbx.Row],
	Values:   transportpb.BandwidthEventValues,
	IdColumn: transportpb.BandwidthEvent_Id,
}

// _fields the fields of the events filters match and charts group by.
var _fields = []eventsql.Field{
	eventsql.Column(transportpb.BandwidthEvent_Protocol),
}

// _measures the numbers the charts aggregate, from (in) and to (out) the
// clients.
var _measures = []chartquery.Measure{
	{
		Field: eventsql.TypedColumn(
			transportpb.BandwidthEvent_BytesIn, dbx.Int8),
		Unit: analyticpb.ChartUnit_CHART_UNIT_BYTES,
	},
	{
		Field: eventsql.TypedColumn(
			transportpb.BandwidthEvent_BytesOut, dbx.Int8),
		Unit: analyticpb.ChartUnit_CHART_UNIT_BYTES,
	},
	{
		Field: eventsql.TypedColumn(
			transportpb.BandwidthEvent_PacketsIn, dbx.Int8),
	},
	{
		Field: eventsql.TypedColumn(
			transportpb.BandwidthEvent_PacketsOut, dbx.Int8),
	},
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "protocol", Fields: []string{
		transportpb.BandwidthEvent_Protocol,
	}},
}

// BandwidthEvents the repo of the events.
type BandwidthEvents = eventreader.Reader[transportpb.BandwidthEvent]

// New returns the repo of the table.AnalyticBandwidthEvent hypertable.
func New(ctx context.Context, engine es.Engine) (*BandwidthEvents, error) {
	return eventreader.New(ctx, engine, _spec)
}
