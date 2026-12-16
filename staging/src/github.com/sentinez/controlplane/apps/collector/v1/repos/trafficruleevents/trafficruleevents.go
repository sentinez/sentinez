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

// Package trafficruleeventsrepo stores the trafficrulepb.TrafficRuleEvent
// records consumed from kafka (sztopic.EventHTTPTrafficRule).
package trafficruleeventsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	trafficrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/traffic/v1"
)

// _spec the reader of the events: their histogram is split by action.
var _spec = eventreader.Spec[trafficrulepb.TrafficRuleEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticTrafficRulesEvent(),
		trafficrulepb.TrafficRuleEvent_MatchedTime,
	),
	Key: trafficrulepb.TrafficRuleEvent_Action,
	Columns: eventsql.Columns{
		RequestId:   trafficrulepb.TrafficRuleEvent_RequestId,
		ResourceId:  trafficrulepb.TrafficRuleEvent_ResourceId,
		MatchedTime: trafficrulepb.TrafficRuleEvent_MatchedTime,
		Fields:      _fields,
	},
	Rollups:  _rollups,
	Select:   trafficrulepb.TrafficRuleEventColumns(),
	Scan:     trafficrulepb.ScanTrafficRuleEvent[dbx.Rows],
	ScanOne:  trafficrulepb.ScanOneTrafficRuleEvent[dbx.Row],
	Values:   trafficrulepb.TrafficRuleEventValues,
	IdColumn: trafficrulepb.TrafficRuleEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order; the action is a rule.v1.TrafficActionType number.
var _fields = []eventsql.Field{
	eventsql.TypedColumn(
		trafficrulepb.TrafficRuleEvent_MatchedTrafficruleIds, dbx.TextArr),
	eventsql.Column(trafficrulepb.TrafficRuleEvent_Action),
	eventsql.Column(trafficrulepb.TrafficRuleEvent_RequestIp),
	eventsql.Column(trafficrulepb.TrafficRuleEvent_RequestDomain),
	eventsql.Column(trafficrulepb.TrafficRuleEvent_RequestPath),
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "domain", Fields: []string{
		trafficrulepb.TrafficRuleEvent_RequestDomain,
	}},
	{Name: "rules", Fields: []string{
		trafficrulepb.TrafficRuleEvent_MatchedTrafficruleIds,
	}},
	{Name: "ip", Fields: []string{trafficrulepb.TrafficRuleEvent_RequestIp}},
	{Name: "path", Fields: []string{
		trafficrulepb.TrafficRuleEvent_RequestPath,
	}},
}

type TrafficRuleEvents struct {
	*eventreader.Reader[trafficrulepb.TrafficRuleEvent]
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
