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

// Package trafficruleeventsrepo stores the deliveryrulepb.TrafficRuleEvent
// records consumed from kafka (sztopic.EventHTTPTrafficRule).
package trafficruleeventsrepo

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

// _spec the reader of the events: their histogram is split by action.
var _spec = eventreader.Spec[deliveryrulepb.TrafficRuleEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticTrafficRulesEvent(),
		deliveryrulepb.TrafficRuleEvent_MatchedTime,
	),
	Key: deliveryrulepb.TrafficRuleEvent_Action,
	Columns: eventsql.Columns{
		RequestId:   deliveryrulepb.TrafficRuleEvent_RequestId,
		ResourceId:  deliveryrulepb.TrafficRuleEvent_ResourceId,
		MatchedTime: deliveryrulepb.TrafficRuleEvent_MatchedTime,
		Fields:      _fields,
	},
	Rollups:  _rollups,
	Select:   deliveryrulepb.TrafficRuleEventColumns(),
	Scan:     deliveryrulepb.ScanTrafficRuleEvent[dbx.Rows],
	ScanOne:  deliveryrulepb.ScanOneTrafficRuleEvent[dbx.Row],
	Values:   deliveryrulepb.TrafficRuleEventValues,
	IdColumn: deliveryrulepb.TrafficRuleEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order; the action is a rule.v1.TrafficActionType number.
var _fields = []eventsql.Field{
	eventsql.TypedColumn(
		deliveryrulepb.TrafficRuleEvent_MatchedTrafficruleIds, dbx.TextArr),
	eventsql.Column(deliveryrulepb.TrafficRuleEvent_Action),
	eventsql.Column(deliveryrulepb.TrafficRuleEvent_RequestIp),
	eventsql.Column(deliveryrulepb.TrafficRuleEvent_RequestDomain),
	eventsql.Column(deliveryrulepb.TrafficRuleEvent_RequestPath),
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "domain", Fields: []string{
		deliveryrulepb.TrafficRuleEvent_RequestDomain,
	}},
	{Name: "rules", Fields: []string{
		deliveryrulepb.TrafficRuleEvent_MatchedTrafficruleIds,
	}},
	{Name: "ip", Fields: []string{deliveryrulepb.TrafficRuleEvent_RequestIp}},
	{Name: "path", Fields: []string{
		deliveryrulepb.TrafficRuleEvent_RequestPath,
	}},
}

type TrafficRuleEvents struct {
	*eventreader.Reader[deliveryrulepb.TrafficRuleEvent]
}

// New returns the repo of the sztable.AnalyticTrafficRulesEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*TrafficRuleEvents, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	return &TrafficRuleEvents{Reader: reader}, nil
}
