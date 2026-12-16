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

// Package secruleeventsrepo stores the secrulepb.SecRuleEvent records consumed
// from kafka: the secrule matches (sztopic.EventHTTPSecRule) and the rate
// limit rejections (sztopic.EventHTTPSecRateLimit), one table each.
package secruleeventsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _filterColumns = eventsql.Columns{
	RequestId:   secrulepb.SecRuleEvent_RequestId,
	ResourceId:  secrulepb.SecRuleEvent_ResourceId,
	MatchedTime: secrulepb.SecRuleEvent_MatchedTime,
	Fields:      _fields,
}

// _fields the fields of the events filters match and top values count,
// in this order; the action is a rule.v1.SecurityActionType number.
var _fields = []eventsql.Field{
	eventsql.TypedColumn(
		secrulepb.SecRuleEvent_MatchedSecruleIds, dbx.TextArr),
	eventsql.Column(secrulepb.SecRuleEvent_Action),
	eventsql.Column(secrulepb.SecRuleEvent_RequestIp),
	eventsql.Column(secrulepb.SecRuleEvent_RequestDomain),
	eventsql.Column(secrulepb.SecRuleEvent_RequestPath),
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "domain", Fields: []string{secrulepb.SecRuleEvent_RequestDomain}},
	{Name: "rules", Fields: []string{
		secrulepb.SecRuleEvent_MatchedSecruleIds,
	}},
	{Name: "ip", Fields: []string{secrulepb.SecRuleEvent_RequestIp}},
	{Name: "path", Fields: []string{secrulepb.SecRuleEvent_RequestPath}},
}

// specOf the reader of the events of the table of sch, whose histogram is
// split by action.
func specOf(sch dbx.Schema) eventreader.Spec[secrulepb.SecRuleEvent] {
	return eventreader.Spec[secrulepb.SecRuleEvent]{
		Hypertable: schema.EventHypertable(sch,
			secrulepb.SecRuleEvent_MatchedTime),
		Columns:  _filterColumns,
		Key:      secrulepb.SecRuleEvent_Action,
		Rollups:  _rollups,
		Select:   secrulepb.SecRuleEventColumns(),
		Scan:     secrulepb.ScanSecRuleEvent[dbx.Rows],
		ScanOne:  secrulepb.ScanOneSecRuleEvent[dbx.Row],
		Values:   secrulepb.SecRuleEventValues,
		IdColumn: secrulepb.SecRuleEvent_Id,
	}
}

type SecRuleEvents struct {
	*eventreader.Reader[secrulepb.SecRuleEvent]
}

// NewSecRules returns the repo of the sztable.AnalyticSecRulesEvent
// hypertable, and of its histograms.
func NewSecRules(ctx context.Context,
	appConf *settingpb.Config) (*SecRuleEvents, error) {
	return newSecRuleEvents(ctx, appConf, schema.AnalyticSecRulesEvent())
}

// NewSecRateLimits returns the repo of the sztable.AnalyticSecRateLimitsEvent
// hypertable, and of its histograms.
func NewSecRateLimits(ctx context.Context,
	appConf *settingpb.Config) (*SecRuleEvents, error) {
	return newSecRuleEvents(ctx, appConf, schema.AnalyticSecRateLimitsEvent())
}

// newSecRuleEvents returns the repo of the hypertable of sch, and of its
// histograms.
func newSecRuleEvents(ctx context.Context, appConf *settingpb.Config,
	sch dbx.Schema) (*SecRuleEvents, error) {
	reader, err := eventreader.New(ctx, appConf, specOf(sch))
	if err != nil {
		return nil, err
	}

	return &SecRuleEvents{Reader: reader}, nil
}
