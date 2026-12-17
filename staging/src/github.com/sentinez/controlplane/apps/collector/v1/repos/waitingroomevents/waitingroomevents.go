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

// Package waitingroomeventsrepo stores the deliveryrulepb.WaitingRoomEvent
// records consumed from kafka (sztopic.EventHTTPWaitingRoom).
package waitingroomeventsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _spec the reader of the events: their histogram is split by outcome.
var _spec = eventreader.Spec[deliveryrulepb.WaitingRoomEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticWaitingRoomsEvent(),
		deliveryrulepb.WaitingRoomEvent_MatchedTime,
	),
	Key: deliveryrulepb.WaitingRoomEvent_Outcome,
	Columns: eventsql.Columns{
		RequestId:   deliveryrulepb.WaitingRoomEvent_RequestId,
		ResourceId:  deliveryrulepb.WaitingRoomEvent_ResourceId,
		MatchedTime: deliveryrulepb.WaitingRoomEvent_MatchedTime,
		Fields:      _fields,
	},
	Rollups:  _rollups,
	Select:   deliveryrulepb.WaitingRoomEventColumns(),
	Scan:     deliveryrulepb.ScanWaitingRoomEvent[dbx.Rows],
	ScanOne:  deliveryrulepb.ScanOneWaitingRoomEvent[dbx.Row],
	Values:   deliveryrulepb.WaitingRoomEventValues,
	IdColumn: deliveryrulepb.WaitingRoomEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order; the outcome is a delivery.v1.WaitingRoomOutcome number.
var _fields = []eventsql.Field{
	eventsql.Column(deliveryrulepb.WaitingRoomEvent_MatchedWaitingroomId),
	eventsql.Column(deliveryrulepb.WaitingRoomEvent_Outcome),
	eventsql.Column(deliveryrulepb.WaitingRoomEvent_RequestIp),
	eventsql.Column(deliveryrulepb.WaitingRoomEvent_RequestDomain),
	eventsql.Column(deliveryrulepb.WaitingRoomEvent_RequestPath),
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "domain", Fields: []string{
		deliveryrulepb.WaitingRoomEvent_RequestDomain,
	}},
	{Name: "rooms", Fields: []string{
		deliveryrulepb.WaitingRoomEvent_MatchedWaitingroomId,
	}},
	{Name: "ip", Fields: []string{deliveryrulepb.WaitingRoomEvent_RequestIp}},
	{Name: "path", Fields: []string{
		deliveryrulepb.WaitingRoomEvent_RequestPath,
	}},
}

type WaitingRoomEvents struct {
	*eventreader.Reader[deliveryrulepb.WaitingRoomEvent]
}

// New returns the repo of the sztable.AnalyticWaitingRoomsEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*WaitingRoomEvents, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	return &WaitingRoomEvents{Reader: reader}, nil
}
