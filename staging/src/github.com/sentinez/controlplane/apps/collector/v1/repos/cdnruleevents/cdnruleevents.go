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

// Package cdnruleeventsrepo stores the deliveryrulepb.CDNRuleEvent
// records consumed from kafka (sztopic.EventHTTPCDNRule).
package cdnruleeventsrepo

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

// _spec the reader of the events: their histogram is split by cache status.
var _spec = eventreader.Spec[deliveryrulepb.CDNRuleEvent]{
	Hypertable: schema.EventHypertable(
		schema.AnalyticCDNRulesEvent(),
		deliveryrulepb.CDNRuleEvent_MatchedTime,
	),
	Key: deliveryrulepb.CDNRuleEvent_CacheStatus,
	Columns: eventsql.Columns{
		RequestId:   deliveryrulepb.CDNRuleEvent_RequestId,
		ResourceId:  deliveryrulepb.CDNRuleEvent_ResourceId,
		MatchedTime: deliveryrulepb.CDNRuleEvent_MatchedTime,
		Fields:      _fields,
	},
	Rollups:  _rollups,
	Select:   deliveryrulepb.CDNRuleEventColumns(),
	Scan:     deliveryrulepb.ScanCDNRuleEvent[dbx.Rows],
	ScanOne:  deliveryrulepb.ScanOneCDNRuleEvent[dbx.Row],
	Values:   deliveryrulepb.CDNRuleEventValues,
	IdColumn: deliveryrulepb.CDNRuleEvent_Id,
}

// _fields the fields of the events filters match and top values count,
// in this order; the cache status is a delivery.v1.CacheStatus number.
var _fields = []eventsql.Field{
	eventsql.Column(deliveryrulepb.CDNRuleEvent_MatchedCdnruleId),
	eventsql.Column(deliveryrulepb.CDNRuleEvent_CacheStatus),
	eventsql.Column(deliveryrulepb.CDNRuleEvent_RequestIp),
	eventsql.Column(deliveryrulepb.CDNRuleEvent_RequestDomain),
	eventsql.Column(deliveryrulepb.CDNRuleEvent_RequestPath),
}

// _rollups the views the charts read: every field is in one.
var _rollups = []chartquery.Rollup{
	{Name: "domain", Fields: []string{
		deliveryrulepb.CDNRuleEvent_RequestDomain,
	}},
	{Name: "rules", Fields: []string{
		deliveryrulepb.CDNRuleEvent_MatchedCdnruleId,
	}},
	{Name: "ip", Fields: []string{deliveryrulepb.CDNRuleEvent_RequestIp}},
	{Name: "path", Fields: []string{
		deliveryrulepb.CDNRuleEvent_RequestPath,
	}},
}

type CDNRuleEvents struct {
	*eventreader.Reader[deliveryrulepb.CDNRuleEvent]
}

// New returns the repo of the sztable.AnalyticCDNRulesEvent
// hypertable, and of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*CDNRuleEvents, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	return &CDNRuleEvents{Reader: reader}, nil
}
