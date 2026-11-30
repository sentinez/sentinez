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

// Package secruleseteventsrepo stores the rulesetpb.SecRulesetEvent
// records consumed from kafka (sztopic.EventHTTPSecRuleset).
package secruleseteventsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	rulesetpb "github.com/sentinez/sentinez/api/proto/sentinez/types/ruleset/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _spec the reader of the events: their histogram is split by behavior.
var _spec = eventreader.Spec[rulesetpb.SecRulesetEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticSecRulesetsEvent(),
		rulesetpb.SecRulesetEvent_MatchedTime,
	),
	Key: rulesetpb.SecRulesetEvent_Behavior,
	Columns: eventsql.Columns{
		RequestId:   rulesetpb.SecRulesetEvent_RequestId,
		ResourceId:  rulesetpb.SecRulesetEvent_ResourceId,
		MatchedTime: rulesetpb.SecRulesetEvent_MatchedTime,
		Fields:      _fields,
	},
	Measures: _measures,
	Rollups:  _rollups,
	Select:   rulesetpb.SecRulesetEventColumns(),
	Scan:     rulesetpb.ScanSecRulesetEvent[dbx.Rows],
	ScanOne:  rulesetpb.ScanOneSecRulesetEvent[dbx.Row],
	Values:   rulesetpb.SecRulesetEventValues,
	IdColumn: rulesetpb.SecRulesetEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order.
var _fields = []eventsql.Field{
	eventsql.TypedColumn(
		rulesetpb.SecRulesetEvent_MatchedRuleIds, dbx.IntArr),
	eventsql.TypedColumn(rulesetpb.SecRulesetEvent_Severities, dbx.TextArr),
	eventsql.TypedColumn(rulesetpb.SecRulesetEvent_Behavior, dbx.Int4),
	eventsql.TypedColumn(rulesetpb.SecRulesetEvent_TotalScore, dbx.Int4),
	eventsql.Column(rulesetpb.SecRulesetEvent_RequestIp),
	eventsql.Column(rulesetpb.SecRulesetEvent_RequestDomain),
	eventsql.Column(rulesetpb.SecRulesetEvent_RequestPath),
}

// _measures the numbers a chart aggregates.
var _measures = []chartquery.Measure{{
	Field: eventsql.TypedColumn(
		rulesetpb.SecRulesetEvent_TotalScore, dbx.Int4),
}}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "score", Fields: []string{rulesetpb.SecRulesetEvent_TotalScore}},
	{Name: "domain", Fields: []string{
		rulesetpb.SecRulesetEvent_RequestDomain,
	}},
	{Name: "severity", Fields: []string{
		rulesetpb.SecRulesetEvent_Severities,
	}},
	{Name: "rules", Fields: []string{
		rulesetpb.SecRulesetEvent_MatchedRuleIds,
	}},
	{Name: "ip", Fields: []string{rulesetpb.SecRulesetEvent_RequestIp}},
	{Name: "path", Fields: []string{rulesetpb.SecRulesetEvent_RequestPath}},
}

type SecRulesetEvents struct {
	*eventreader.Reader[rulesetpb.SecRulesetEvent]
}

// New returns the repo of the sztable.AnalyticSecRulesetsEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*SecRulesetEvents, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	return &SecRulesetEvents{Reader: reader}, nil
}
