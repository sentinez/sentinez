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
	"time"

	"github.com/sentinez/controlplane/pkg/retention"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	"github.com/sentinez/pkg/sztable"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	auditpb "github.com/sentinez/sentinez/api/proto/sentinez/types/audit/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	rulesetpb "github.com/sentinez/sentinez/api/proto/sentinez/types/ruleset/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	trafficrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/traffic/v1"
)

const _eventChunkInterval = 24 * time.Hour

// EventHypertable the hypertable of the event table s, partitioned by
// timeColumn, a column of unix milliseconds, kept for retention.Events.
func EventHypertable(s dbx.Schema,
	timeColumn string) timescale.Hypertable {
	return timescale.Hypertable{
		Schema:        s,
		TimeColumn:    timeColumn,
		ChunkInterval: _eventChunkInterval,
		Retention:     retention.Events,
	}
}

// resourceTime the index of the events of a resource over a time range: one
// ordered scan of the range per chunk. The request ids of the http events
// are served by the unique (id, time) key of their hypertable.
func resourceTime(resourceColumn, timeColumn string) dbx.Index {
	return dbx.Index{
		Columns: []string{resourceColumn, timeColumn},
		Method:  dbx.BTree,
	}
}

// ruleEventIndexes the indexes of a table of rule events: by time, by
// resource over time and by request.
func ruleEventIndexes(resourceColumn, timeColumn,
	requestColumn string) []dbx.Index {
	return []dbx.Index{
		{Column: timeColumn, Method: dbx.BTree},
		resourceTime(resourceColumn, timeColumn),
		{Column: requestColumn, Method: dbx.BTree},
	}
}

// AnalyticActivities the schema of the sztable.AnalyticActivities table.
func AnalyticActivities() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.AnalyticActivities,
		CreatedAt: analyticpb.Activity_OwnerCreatedAt,
		UpdatedAt: analyticpb.Activity_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: analyticpb.Activity_Id, Type: dbx.Text},
			{Name: analyticpb.Activity_OwnerResourceId, Type: dbx.Text},
			{Name: analyticpb.Activity_OwnerTenantId, Type: dbx.Text},
			{Name: analyticpb.Activity_UniqueVisitor, Type: dbx.IntArr},
		},
	}
}

// AnalyticDashboards the schema of the sztable.AnalyticDashboards table.
func AnalyticDashboards() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.AnalyticDashboards,
		CreatedAt: analyticpb.Dashboard_OwnerCreatedAt,
		UpdatedAt: analyticpb.Dashboard_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: analyticpb.Dashboard_Id, Type: dbx.Text},
			{Name: analyticpb.Dashboard_Name, Type: dbx.Text},
			{Name: analyticpb.Dashboard_Description, Type: dbx.Text},
			{Name: analyticpb.Dashboard_Layout, Type: dbx.JSONB},
			{Name: analyticpb.Dashboard_OwnerResourceId, Type: dbx.Text},
			{Name: analyticpb.Dashboard_OwnerTenantId, Type: dbx.Text},
		},
		Indexes: []dbx.Index{{
			Column: analyticpb.Dashboard_OwnerResourceId,
			Method: dbx.BTree,
		}},
	}
}

// AnalyticSecRulesEvent the schema of the sztable.AnalyticSecRulesEvent
// table: the secrulepb.SecRuleEvent records of the sztopic.EventHTTPSecRule
// topic.
func AnalyticSecRulesEvent() dbx.Schema {
	return secRuleEvents(sztable.AnalyticSecRulesEvent)
}

// AnalyticSecRateLimitsEvent the schema of the
// sztable.AnalyticSecRateLimitsEvent table: the secrulepb.SecRuleEvent records
// of the sztopic.EventHTTPSecRateLimit topic.
func AnalyticSecRateLimitsEvent() dbx.Schema {
	return secRuleEvents(sztable.AnalyticSecRateLimitsEvent)
}

// AnalyticSecRulesetsEvent the schema of the
// sztable.AnalyticSecRulesetsEvent table: the rulesetpb.SecRulesetEvent
// records of the sztopic.EventHTTPSecRuleset topic.
func AnalyticSecRulesetsEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticSecRulesetsEvent,
		Columns: []dbx.Column{
			{Name: rulesetpb.SecRulesetEvent_Id, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_MatchedRuleIds, Type: dbx.IntArr},
			{Name: rulesetpb.SecRulesetEvent_Severities, Type: dbx.TextArr},
			{Name: rulesetpb.SecRulesetEvent_Messages, Type: dbx.TextArr},
			{Name: rulesetpb.SecRulesetEvent_TotalScore, Type: dbx.Int4},
			{Name: rulesetpb.SecRulesetEvent_MatchedTime, Type: dbx.Int8},
			{Name: rulesetpb.SecRulesetEvent_ResourceId, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_TenantId, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RuleType, Type: dbx.Int4},
			{Name: rulesetpb.SecRulesetEvent_RequestIp, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RequestDomain, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RequestScheme, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RequestPath, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RequestQuery, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_RequestId, Type: dbx.Text},
			{Name: rulesetpb.SecRulesetEvent_Behavior, Type: dbx.Int4},
		},
		Indexes: ruleEventIndexes(rulesetpb.SecRulesetEvent_ResourceId,
			rulesetpb.SecRulesetEvent_MatchedTime,
			rulesetpb.SecRulesetEvent_RequestId),
	}
}

// AnalyticTrafficRulesEvent the schema of the
// sztable.AnalyticTrafficRulesEvent table: the
// trafficrulepb.TrafficRuleEvent records of the
// sztopic.EventHTTPTrafficRule topic, one per request matched by traffic
// rules.
func AnalyticTrafficRulesEvent() dbx.Schema {
	return dbx.Schema{
		Table:   sztable.AnalyticTrafficRulesEvent,
		Columns: trafficRuleEventColumns(),
		Indexes: ruleEventIndexes(
			trafficrulepb.TrafficRuleEvent_ResourceId,
			trafficrulepb.TrafficRuleEvent_MatchedTime,
			trafficrulepb.TrafficRuleEvent_RequestId),
	}
}

// trafficRuleEventColumns the columns of trafficrulepb.TrafficRuleEvent.
func trafficRuleEventColumns() []dbx.Column {
	return []dbx.Column{
		{Name: trafficrulepb.TrafficRuleEvent_Id, Type: dbx.Text},
		{
			Name: trafficrulepb.TrafficRuleEvent_MatchedTrafficruleIds,
			Type: dbx.TextArr,
		},
		{Name: trafficrulepb.TrafficRuleEvent_Messages, Type: dbx.TextArr},
		{Name: trafficrulepb.TrafficRuleEvent_ResourceId, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_TenantId, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_MatchedTime, Type: dbx.Int8},
		{Name: trafficrulepb.TrafficRuleEvent_Action, Type: dbx.Int4},
		{Name: trafficrulepb.TrafficRuleEvent_RequestDomain, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_RequestScheme, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_RequestPath, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_RequestQuery, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_RequestIp, Type: dbx.Text},
		{Name: trafficrulepb.TrafficRuleEvent_RequestId, Type: dbx.Text},
	}
}

// AnalyticHttpIngressEvent the schema of the
// sztable.AnalyticHttpIngressEvent table: the httppb.IngressEvent records
// of the sztopic.EventHTTPIngress topic, one per request of the edge.
func AnalyticHttpIngressEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticHttpIngressEvent,
		Columns: []dbx.Column{
			{Name: httppb.IngressEvent_Id, Type: dbx.Text},
			{Name: httppb.IngressEvent_Method, Type: dbx.Text},
			{Name: httppb.IngressEvent_Scheme, Type: dbx.Text},
			{Name: httppb.IngressEvent_Host, Type: dbx.Text},
			{Name: httppb.IngressEvent_Path, Type: dbx.Text},
			{Name: httppb.IngressEvent_Queries, Type: dbx.Text},
			{Name: httppb.IngressEvent_Headers, Type: dbx.Text},
			{Name: httppb.IngressEvent_Protocol, Type: dbx.Text},
			{Name: httppb.IngressEvent_RemoteAddress, Type: dbx.Text},
			{Name: httppb.IngressEvent_Status, Type: dbx.Int4},
			{Name: httppb.IngressEvent_UserAgent, Type: dbx.Text},
			{Name: httppb.IngressEvent_Asn, Type: dbx.Int8},
			{Name: httppb.IngressEvent_Country, Type: dbx.Text},
			{Name: httppb.IngressEvent_ContentType, Type: dbx.Text},
			{Name: httppb.IngressEvent_Timestamp, Type: dbx.Int8},
			{Name: httppb.IngressEvent_Fingerprint, Type: dbx.Text},
			{Name: httppb.IngressEvent_ClientIp, Type: dbx.Text},
			{Name: httppb.IngressEvent_ResourceId, Type: dbx.Text},
			{Name: httppb.IngressEvent_TenantId, Type: dbx.Text},
		},
		Indexes: []dbx.Index{
			{Column: httppb.IngressEvent_Timestamp, Method: dbx.BTree},
			resourceTime(httppb.IngressEvent_ResourceId,
				httppb.IngressEvent_Timestamp),
		},
	}
}

// AnalyticHttpEgressEvent the schema of the sztable.AnalyticHttpEgressEvent
// table: the httppb.EgressEvent records of the sztopic.EventHTTPEgress
// topic, one per request the edge proxied to its upstream origin.
func AnalyticHttpEgressEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticHttpEgressEvent,
		Columns: []dbx.Column{
			{Name: httppb.EgressEvent_Id, Type: dbx.Text},
			{Name: httppb.EgressEvent_Upstream, Type: dbx.Text},
			{Name: httppb.EgressEvent_Method, Type: dbx.Text},
			{Name: httppb.EgressEvent_Scheme, Type: dbx.Text},
			{Name: httppb.EgressEvent_Path, Type: dbx.Text},
			{Name: httppb.EgressEvent_Queries, Type: dbx.Text},
			{Name: httppb.EgressEvent_Status, Type: dbx.Int4},
			{Name: httppb.EgressEvent_ContentType, Type: dbx.Text},
			{Name: httppb.EgressEvent_ContentLength, Type: dbx.Int8},
			{Name: httppb.EgressEvent_LatencyMicros, Type: dbx.Int8},
			{Name: httppb.EgressEvent_Timestamp, Type: dbx.Int8},
			{Name: httppb.EgressEvent_ResourceId, Type: dbx.Text},
			{Name: httppb.EgressEvent_TenantId, Type: dbx.Text},
			{Name: httppb.EgressEvent_Protocol, Type: dbx.Text},
			{Name: httppb.EgressEvent_Headers, Type: dbx.Text},
		},
		Indexes: []dbx.Index{
			{Column: httppb.EgressEvent_Timestamp, Method: dbx.BTree},
			resourceTime(httppb.EgressEvent_ResourceId,
				httppb.EgressEvent_Timestamp),
		},
	}
}

// AnalyticAuditLogsEvent the schema of the sztable.AnalyticAuditLogsEvent
// table: the auditpb.AuditLog records of the sztopic.EventActivityAuditLog
// topic, one per call of an audited control plane method.
func AnalyticAuditLogsEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticAuditLogsEvent,
		Columns: []dbx.Column{
			{Name: auditpb.AuditLog_Id, Type: dbx.Text},
			{Name: auditpb.AuditLog_Method, Type: dbx.Text},
			{Name: auditpb.AuditLog_UserId, Type: dbx.Text},
			{Name: auditpb.AuditLog_Name, Type: dbx.Text},
			{Name: auditpb.AuditLog_ControlPlane, Type: dbx.Int4},
			{Name: auditpb.AuditLog_RemoteAddr, Type: dbx.Text},
			{Name: auditpb.AuditLog_UserAgent, Type: dbx.Text},
			{Name: auditpb.AuditLog_Request, Type: dbx.JSONB},
			{Name: auditpb.AuditLog_Code, Type: dbx.Int4},
			{Name: auditpb.AuditLog_Error, Type: dbx.Text},
			{Name: auditpb.AuditLog_Latency, Type: dbx.Interval},
			{Name: auditpb.AuditLog_TenantId, Type: dbx.Text},
			{Name: auditpb.AuditLog_Timestamp, Type: dbx.Int8},
			{Name: auditpb.AuditLog_ResourceId, Type: dbx.Text},
			{Name: auditpb.AuditLog_Change, Type: dbx.JSONB},
		},
		Indexes: []dbx.Index{
			{Column: auditpb.AuditLog_Timestamp, Method: dbx.BTree},
			resourceTime(auditpb.AuditLog_ResourceId,
				auditpb.AuditLog_Timestamp),
			resourceTime(auditpb.AuditLog_TenantId,
				auditpb.AuditLog_Timestamp),
			resourceTime(auditpb.AuditLog_UserId,
				auditpb.AuditLog_Timestamp),
		},
	}
}

// secRuleEvents the schema of a table of secrulepb.SecRuleEvent.
func secRuleEvents(table dbx.Table) dbx.Schema {
	return dbx.Schema{
		Table: table,
		Columns: []dbx.Column{
			{Name: secrulepb.SecRuleEvent_Id, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_MatchedSecruleIds, Type: dbx.TextArr},
			{Name: secrulepb.SecRuleEvent_Messages, Type: dbx.TextArr},
			{Name: secrulepb.SecRuleEvent_ResourceId, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_TenantId, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_MatchedTime, Type: dbx.Int8},
			{Name: secrulepb.SecRuleEvent_Action, Type: dbx.Int4},
			{Name: secrulepb.SecRuleEvent_RuleType, Type: dbx.Int4},
			{Name: secrulepb.SecRuleEvent_RequestDomain, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_RequestScheme, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_RequestPath, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_RequestQuery, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_RequestIp, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_RequestId, Type: dbx.Text},
			{Name: secrulepb.SecRuleEvent_Tags, Type: dbx.JSONB},
		},
		Indexes: ruleEventIndexes(secrulepb.SecRuleEvent_ResourceId,
			secrulepb.SecRuleEvent_MatchedTime,
			secrulepb.SecRuleEvent_RequestId),
	}
}
