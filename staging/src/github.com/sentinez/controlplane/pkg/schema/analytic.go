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

	"github.com/sentinez/common/szstorage/dbx"
	sztable "github.com/sentinez/common/szstorage/table"
	"github.com/sentinez/controlplane/pkg/retention"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

const (
	_eventChunkInterval = 24 * time.Hour
	// _eventCompressAfter the age the chunks of events are compressed at.
	// The later events are still written, slower: ex. those of a collector
	// down for longer.
	_eventCompressAfter = 3 * 24 * time.Hour
	// _eventResource the column of the resource, the same in every event
	// table: the events are read by resource.
	_eventResource = httppb.IngressEvent_ResourceId
)

// EventTable the time series of the event table s, partitioned by
// timeColumn, a column of unix milliseconds, kept for retention.Events and
// compressed after _eventCompressAfter.
func EventTable(s dbx.Schema, timeColumn string) dbx.TimeSeries {
	return dbx.TimeSeries{
		Schema:     s,
		TimeColumn: timeColumn,
		Partition:  _eventChunkInterval,
		Retention:  retention.Events,
		Compression: dbx.Compression{
			After:     _eventCompressAfter,
			SegmentBy: _eventResource,
		},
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

// AnalyticRecaps the schema of the sztable.AnalyticRecaps table: one recap
// per tenant and month.
func AnalyticRecaps() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.AnalyticRecaps,
		CreatedAt: analyticpb.Recap_MetadataCreatedAt,
		UpdatedAt: analyticpb.Recap_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: analyticpb.Recap_Id, Type: dbx.Text},
			{Name: analyticpb.Recap_TenantId, Type: dbx.Text},
			{Name: analyticpb.Recap_PeriodStart, Type: dbx.Timestamp},
			{Name: analyticpb.Recap_PeriodEnd, Type: dbx.Timestamp},
			{Name: analyticpb.Recap_Summary, Type: dbx.JSONB},
		},
		Indexes: []dbx.Index{{
			Columns: []string{
				analyticpb.Recap_TenantId, analyticpb.Recap_PeriodStart,
			},
			Method: dbx.BTree,
			Unique: true,
		}},
	}
}

// AnalyticSecRulesEvent the schema of the sztable.AnalyticSecRulesEvent
// table: the secpb.SecRuleEvent records of the topic.EventHTTPSecRule
// topic.
func AnalyticSecRulesEvent() dbx.Schema {
	return secRuleEvents(sztable.AnalyticSecRulesEvent)
}

// AnalyticSecRateLimitsEvent the schema of the
// sztable.AnalyticSecRateLimitsEvent table: the secpb.SecRuleEvent records
// of the topic.EventHTTPSecRateLimit topic.
func AnalyticSecRateLimitsEvent() dbx.Schema {
	return secRuleEvents(sztable.AnalyticSecRateLimitsEvent)
}

// AnalyticSecRulesetsEvent the schema of the
// sztable.AnalyticSecRulesetsEvent table: the secpb.SecRulesetEvent
// records of the topic.EventHTTPSecRuleset topic.
func AnalyticSecRulesetsEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticSecRulesetsEvent,
		Columns: []dbx.Column{
			{Name: secpb.SecRulesetEvent_Id, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_MatchedRuleIds, Type: dbx.IntArr},
			{Name: secpb.SecRulesetEvent_Severities, Type: dbx.TextArr},
			{Name: secpb.SecRulesetEvent_Messages, Type: dbx.TextArr},
			{Name: secpb.SecRulesetEvent_TotalScore, Type: dbx.Int4},
			{Name: secpb.SecRulesetEvent_MatchedTime, Type: dbx.Int8},
			{Name: secpb.SecRulesetEvent_ResourceId, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_TenantId, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RuleType, Type: dbx.Int4},
			{Name: secpb.SecRulesetEvent_RequestIp, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RequestDomain, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RequestScheme, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RequestPath, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RequestQuery, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_RequestId, Type: dbx.Text},
			{Name: secpb.SecRulesetEvent_Behavior, Type: dbx.Int4},
		},
		Indexes: ruleEventIndexes(secpb.SecRulesetEvent_ResourceId,
			secpb.SecRulesetEvent_MatchedTime,
			secpb.SecRulesetEvent_RequestId),
	}
}

// AnalyticTrafficRulesEvent the schema of the
// sztable.AnalyticTrafficRulesEvent table: the
// deliveryrulepb.TrafficRuleEvent records of the
// topic.EventHTTPTrafficRule topic, one per request matched by traffic
// rules.
func AnalyticTrafficRulesEvent() dbx.Schema {
	return dbx.Schema{
		Table:   sztable.AnalyticTrafficRulesEvent,
		Columns: trafficRuleEventColumns(),
		Indexes: ruleEventIndexes(
			deliveryrulepb.TrafficRuleEvent_ResourceId,
			deliveryrulepb.TrafficRuleEvent_MatchedTime,
			deliveryrulepb.TrafficRuleEvent_RequestId),
	}
}

// trafficRuleEventColumns the columns of deliveryrulepb.TrafficRuleEvent.
func trafficRuleEventColumns() []dbx.Column {
	return []dbx.Column{
		{Name: deliveryrulepb.TrafficRuleEvent_Id, Type: dbx.Text},
		{
			Name: deliveryrulepb.TrafficRuleEvent_MatchedTrafficruleIds,
			Type: dbx.TextArr,
		},
		{Name: deliveryrulepb.TrafficRuleEvent_Messages, Type: dbx.TextArr},
		{Name: deliveryrulepb.TrafficRuleEvent_ResourceId, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_TenantId, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_MatchedTime, Type: dbx.Int8},
		{Name: deliveryrulepb.TrafficRuleEvent_Action, Type: dbx.Int4},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestDomain, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestScheme, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestPath, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestQuery, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestIp, Type: dbx.Text},
		{Name: deliveryrulepb.TrafficRuleEvent_RequestId, Type: dbx.Text},
	}
}

// AnalyticCDNRulesEvent the schema of the
// sztable.AnalyticCDNRulesEvent table: the
// deliveryrulepb.CDNRuleEvent records of the
// topic.EventHTTPCDNRule topic, one per request matched by CDN
// rules.
func AnalyticCDNRulesEvent() dbx.Schema {
	return dbx.Schema{
		Table:   sztable.AnalyticCDNRulesEvent,
		Columns: cdnRuleEventColumns(),
		Indexes: ruleEventIndexes(
			deliveryrulepb.CDNRuleEvent_ResourceId,
			deliveryrulepb.CDNRuleEvent_MatchedTime,
			deliveryrulepb.CDNRuleEvent_RequestId),
	}
}

// cdnRuleEventColumns the columns of deliveryrulepb.CDNRuleEvent.
func cdnRuleEventColumns() []dbx.Column {
	return []dbx.Column{
		{Name: deliveryrulepb.CDNRuleEvent_Id, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_MatchedCdnruleId, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_Message, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_ResourceId, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_TenantId, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_MatchedTime, Type: dbx.Int8},
		{Name: deliveryrulepb.CDNRuleEvent_CacheStatus, Type: dbx.Int4},
		{Name: deliveryrulepb.CDNRuleEvent_ResponseStatus, Type: dbx.Int4},
		{Name: deliveryrulepb.CDNRuleEvent_RequestDomain, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_RequestScheme, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_RequestPath, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_RequestQuery, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_RequestIp, Type: dbx.Text},
		{Name: deliveryrulepb.CDNRuleEvent_RequestId, Type: dbx.Text},
	}
}

// AnalyticWaitingRoomsEvent the schema of the
// sztable.AnalyticWaitingRoomsEvent table: the
// deliveryrulepb.WaitingRoomEvent records of the
// topic.EventHTTPWaitingRoom topic, one per request matched by waiting
// rooms.
func AnalyticWaitingRoomsEvent() dbx.Schema {
	return dbx.Schema{
		Table:   sztable.AnalyticWaitingRoomsEvent,
		Columns: waitingRoomEventColumns(),
		Indexes: ruleEventIndexes(
			deliveryrulepb.WaitingRoomEvent_ResourceId,
			deliveryrulepb.WaitingRoomEvent_MatchedTime,
			deliveryrulepb.WaitingRoomEvent_RequestId),
	}
}

// waitingRoomEventColumns the columns of deliveryrulepb.WaitingRoomEvent.
func waitingRoomEventColumns() []dbx.Column {
	return []dbx.Column{
		{Name: deliveryrulepb.WaitingRoomEvent_Id, Type: dbx.Text},
		{
			Name: deliveryrulepb.WaitingRoomEvent_MatchedWaitingroomId,
			Type: dbx.Text,
		},
		{Name: deliveryrulepb.WaitingRoomEvent_Message, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_ResourceId, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_TenantId, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_MatchedTime, Type: dbx.Int8},
		{Name: deliveryrulepb.WaitingRoomEvent_Outcome, Type: dbx.Int4},
		{Name: deliveryrulepb.WaitingRoomEvent_Position, Type: dbx.Int8},
		{Name: deliveryrulepb.WaitingRoomEvent_Ticket, Type: dbx.Int8},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestDomain, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestScheme, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestPath, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestQuery, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestIp, Type: dbx.Text},
		{Name: deliveryrulepb.WaitingRoomEvent_RequestId, Type: dbx.Text},
	}
}

// AnalyticHttpIngressEvent the schema of the
// sztable.AnalyticHttpIngressEvent table: the httppb.IngressEvent records
// of the topic.EventHTTPIngress topic, one per request of the edge.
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
			{Name: httppb.IngressEvent_RequestBytes, Type: dbx.Int8},
			{Name: httppb.IngressEvent_ResponseBytes, Type: dbx.Int8},
			{Name: httppb.IngressEvent_DurationMicros, Type: dbx.Int8},
			{Name: httppb.IngressEvent_ResponseContentType, Type: dbx.Text},
			{Name: httppb.IngressEvent_TlsGroup, Type: dbx.Text},
		},
		Indexes: []dbx.Index{
			{Column: httppb.IngressEvent_Timestamp, Method: dbx.BTree},
			resourceTime(httppb.IngressEvent_ResourceId,
				httppb.IngressEvent_Timestamp),
		},
	}
}

// AnalyticHttpEgressEvent the schema of the sztable.AnalyticHttpEgressEvent
// table: the httppb.EgressEvent records of the topic.EventHTTPEgress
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

// AnalyticBandwidthEvent the schema of the sztable.AnalyticBandwidthEvent
// table: the transportpb.BandwidthEvent records of the
// topic.EventNetworkBandwidth topic, one per resource, protocol and period
// of a dataplane.
func AnalyticBandwidthEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticBandwidthEvent,
		Columns: []dbx.Column{
			{Name: transportpb.BandwidthEvent_Id, Type: dbx.Text},
			{Name: transportpb.BandwidthEvent_ResourceId, Type: dbx.Text},
			{Name: transportpb.BandwidthEvent_TenantId, Type: dbx.Text},
			{Name: transportpb.BandwidthEvent_Node, Type: dbx.Text},
			{Name: transportpb.BandwidthEvent_Protocol, Type: dbx.Text},
			{Name: transportpb.BandwidthEvent_BytesIn, Type: dbx.Int8},
			{Name: transportpb.BandwidthEvent_BytesOut, Type: dbx.Int8},
			{Name: transportpb.BandwidthEvent_PacketsIn, Type: dbx.Int8},
			{Name: transportpb.BandwidthEvent_PacketsOut, Type: dbx.Int8},
			{Name: transportpb.BandwidthEvent_Timestamp, Type: dbx.Int8},
		},
		Indexes: []dbx.Index{
			{
				Column: transportpb.BandwidthEvent_Timestamp,
				Method: dbx.BTree,
			},
			resourceTime(transportpb.BandwidthEvent_ResourceId,
				transportpb.BandwidthEvent_Timestamp),
		},
	}
}

// AnalyticAuditLogsEvent the schema of the sztable.AnalyticAuditLogsEvent
// table: the observepb.AuditLog records of the topic.EventActivityAuditLog
// topic, one per call of an audited control plane method.
func AnalyticAuditLogsEvent() dbx.Schema {
	return dbx.Schema{
		Table: sztable.AnalyticAuditLogsEvent,
		Columns: []dbx.Column{
			{Name: observepb.AuditLog_Id, Type: dbx.Text},
			{Name: observepb.AuditLog_Method, Type: dbx.Text},
			{Name: observepb.AuditLog_UserId, Type: dbx.Text},
			{Name: observepb.AuditLog_Name, Type: dbx.Text},
			{Name: observepb.AuditLog_Site, Type: dbx.Int4},
			{Name: observepb.AuditLog_RemoteAddr, Type: dbx.Text},
			{Name: observepb.AuditLog_UserAgent, Type: dbx.Text},
			{Name: observepb.AuditLog_Request, Type: dbx.JSONB},
			{Name: observepb.AuditLog_Code, Type: dbx.Int4},
			{Name: observepb.AuditLog_Error, Type: dbx.Text},
			{Name: observepb.AuditLog_Latency, Type: dbx.Interval},
			{Name: observepb.AuditLog_TenantId, Type: dbx.Text},
			{Name: observepb.AuditLog_Timestamp, Type: dbx.Int8},
			{Name: observepb.AuditLog_ResourceId, Type: dbx.Text},
			{Name: observepb.AuditLog_Change, Type: dbx.JSONB},
		},
		Indexes: []dbx.Index{
			{Column: observepb.AuditLog_Timestamp, Method: dbx.BTree},
			resourceTime(observepb.AuditLog_ResourceId,
				observepb.AuditLog_Timestamp),
			resourceTime(observepb.AuditLog_TenantId,
				observepb.AuditLog_Timestamp),
			resourceTime(observepb.AuditLog_UserId,
				observepb.AuditLog_Timestamp),
		},
	}
}

// secRuleEvents the schema of a table of secpb.SecRuleEvent.
func secRuleEvents(table dbx.Table) dbx.Schema {
	return dbx.Schema{
		Table: table,
		Columns: []dbx.Column{
			{Name: secpb.SecRuleEvent_Id, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_MatchedSecruleIds, Type: dbx.TextArr},
			{Name: secpb.SecRuleEvent_Messages, Type: dbx.TextArr},
			{Name: secpb.SecRuleEvent_ResourceId, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_TenantId, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_MatchedTime, Type: dbx.Int8},
			{Name: secpb.SecRuleEvent_Action, Type: dbx.Int4},
			{Name: secpb.SecRuleEvent_RuleType, Type: dbx.Int4},
			{Name: secpb.SecRuleEvent_RequestDomain, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_RequestScheme, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_RequestPath, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_RequestQuery, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_RequestIp, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_RequestId, Type: dbx.Text},
			{Name: secpb.SecRuleEvent_Tags, Type: dbx.JSONB},
		},
		Indexes: ruleEventIndexes(secpb.SecRuleEvent_ResourceId,
			secpb.SecRuleEvent_MatchedTime,
			secpb.SecRuleEvent_RequestId),
	}
}
