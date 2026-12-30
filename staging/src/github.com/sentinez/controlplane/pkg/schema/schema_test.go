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

package schema

import (
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

// scannedColumnsTest a table and the columns the generated scanner of its
// model selects.
type scannedColumnsTest struct {
	name        string
	giveSchema  dbx.Schema
	giveColumns []string
}

// TestScannedColumnsInSchema checks that every column the generated
// scanner of a model selects is a column of its table.
func TestScannedColumnsInSchema(t *testing.T) {
	for _, tt := range scannedColumnsTests() {
		t.Run(tt.name, func(t *testing.T) {
			stored := append(tt.giveSchema.ColumnNames(),
				tt.giveSchema.CreatedAtColumn(),
				tt.giveSchema.UpdatedAtColumn())

			assert.Subset(t, stored, tt.giveColumns)
		})
	}
}

func scannedColumnsTests() []scannedColumnsTest {
	return append(tableColumnsTests(), ruleEventColumnsTests()...)
}

// ruleEventColumnsTests the event tables of the rules of the edge.
func ruleEventColumnsTests() []scannedColumnsTest {
	return []scannedColumnsTest{
		{"secrule evt", AnalyticSecRulesEvent(), _secRuleEventColumns},
		{"ratelimit evt", AnalyticSecRateLimitsEvent(), _secRuleEventColumns},
		{"ruleset evt", AnalyticSecRulesetsEvent(), _rulesetEventColumns},
		{"traffic evt", AnalyticTrafficRulesEvent(), _trafficEventColumns},
		{"cdn evt", AnalyticCDNRulesEvent(), _cdnEventColumns},
		{"room evt", AnalyticWaitingRoomsEvent(), _roomEventColumns},
	}
}

func tableColumnsTests() []scannedColumnsTest {
	return []scannedColumnsTest{
		{"users", IAMUsers(), iampb.UserColumns()},
		{"accounts", IAMAccounts(), iampb.AccountColumns()},
		{"tenants", Tenants(), platformpb.TenantColumns()},
		{"members", PlatformMembers(), platformpb.MemberColumns()},
		{"resources", PlatformResources(), platformpb.ResourceColumns()},
		{"secrules", SecuritySecRules(), securitypb.SecRuleColumns()},
		{
			"ratelimits", SecuritySecRateLimits(),
			securitypb.SecRateLimitColumns(),
		},
		{"rulesets", SecuritySecRulesets(), securitypb.SecRulesetColumns()},
		{"bots", SecurityBots(), observepb.BotColumns()},
		{
			"trafficrules", DeliveryTrafficRules(),
			deliverypb.TrafficRuleColumns(),
		},
		{"cdnrules", DeliveryCDNRules(), deliverypb.CDNRuleColumns()},
		{
			"waitingroomrules", DeliveryWaitingRoomRules(),
			deliverypb.WaitingRoomRuleColumns(),
		},
		{"activities", AnalyticActivities(), analyticpb.ActivityColumns()},
		{"dashboards", AnalyticDashboards(), analyticpb.DashboardColumns()},
		{"recaps", AnalyticRecaps(), analyticpb.RecapColumns()},
		{"notifications", CommsNotifications(), _notificationColumns},
		{"reads", CommsNotificationReads(), _notificationReadColumns},
		{"ingress evt", AnalyticHttpIngressEvent(), _ingressEventColumns},
		{"egress evt", AnalyticHttpEgressEvent(), _egressEventColumns},
		{"bandwidth", AnalyticBandwidthEvent(), _bandwidthColumns},
		{"audit logs", AnalyticAuditLogsEvent(), observepb.AuditLogColumns()},
	}
}

var (
	_secRuleEventColumns = secpb.SecRuleEventColumns()
	_rulesetEventColumns = secpb.SecRulesetEventColumns()
	_trafficEventColumns = deliveryrulepb.TrafficRuleEventColumns()
	_cdnEventColumns     = deliveryrulepb.CDNRuleEventColumns()
	_roomEventColumns    = deliveryrulepb.WaitingRoomEventColumns()
	_ingressEventColumns = httppb.IngressEventColumns()
	_egressEventColumns  = httppb.EgressEventColumns()
	_bandwidthColumns    = transportpb.BandwidthEventColumns()

	_notificationColumns     = commspb.NotificationColumns()
	_notificationReadColumns = commspb.NotificationReadColumns()
)

// eventIndexTest a table of events and the column of its time.
type eventIndexTest struct {
	name       string
	giveSchema dbx.Schema
	giveTime   string
}

// indexedColumns the columns of each index of s.
func indexedColumns(s dbx.Schema) [][]string {
	indexed := make([][]string, 0, len(s.Indexes))
	for _, index := range s.Indexes {
		indexed = append(indexed, index.ColumnNames())
	}

	return indexed
}

// TestEventResourceTimeIndex checks that the events of a resource over a
// time range are served by one index.
func TestEventResourceTimeIndex(t *testing.T) {
	tests := []eventIndexTest{
		{"secrule", AnalyticSecRulesEvent(), "matched_time"},
		{"ratelimit", AnalyticSecRateLimitsEvent(), "matched_time"},
		{"ruleset", AnalyticSecRulesetsEvent(), "matched_time"},
		{"traffic rule", AnalyticTrafficRulesEvent(), "matched_time"},
		{"cdn rule", AnalyticCDNRulesEvent(), "matched_time"},
		{"waiting room", AnalyticWaitingRoomsEvent(), "matched_time"},
		{"ingress", AnalyticHttpIngressEvent(), "timestamp"},
		{"egress", AnalyticHttpEgressEvent(), "timestamp"},
		{"bandwidth", AnalyticBandwidthEvent(), "timestamp"},
		{"audit logs", AnalyticAuditLogsEvent(), "timestamp"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, indexedColumns(tt.giveSchema),
				[]string{"resource_id", tt.giveTime})
		})
	}
}

// TestRuleEventRequestIndex checks that the events of a request are
// served by an index; the http events are by the unique (id, time) key of
// their hypertable.
func TestRuleEventRequestIndex(t *testing.T) {
	tests := []eventIndexTest{
		{name: "secrule", giveSchema: AnalyticSecRulesEvent()},
		{name: "ratelimit", giveSchema: AnalyticSecRateLimitsEvent()},
		{name: "ruleset", giveSchema: AnalyticSecRulesetsEvent()},
		{name: "traffic rule", giveSchema: AnalyticTrafficRulesEvent()},
		{name: "cdn rule", giveSchema: AnalyticCDNRulesEvent()},
		{name: "waiting room", giveSchema: AnalyticWaitingRoomsEvent()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, indexedColumns(tt.giveSchema),
				[]string{"request_id"})
		})
	}
}
