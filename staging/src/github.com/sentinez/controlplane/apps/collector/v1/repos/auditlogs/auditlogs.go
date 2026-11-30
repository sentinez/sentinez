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

// Package auditlogsrepo stores the auditpb.AuditLog records consumed from
// kafka (sztopic.EventActivityAuditLog).
package auditlogsrepo

import (
	"context"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventreader"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/retention"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	auditpb "github.com/sentinez/sentinez/api/proto/sentinez/types/audit/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _spec the reader of the logs: their histogram is split by grpc code.
var _spec = eventreader.Spec[auditpb.AuditLog]{
	Hypertable: hypertable(),
	Key:        auditpb.AuditLog_Code,
	Columns: eventsql.Columns{
		RequestId:   auditpb.AuditLog_Id,
		ResourceId:  auditpb.AuditLog_ResourceId,
		TenantId:    auditpb.AuditLog_TenantId,
		MatchedTime: auditpb.AuditLog_Timestamp,
		Fields:      _fields,
	},
	Select:   auditpb.AuditLogColumns(),
	Scan:     auditpb.ScanAuditLog[dbx.Rows],
	ScanOne:  auditpb.ScanOneAuditLog[dbx.Row],
	Values:   auditpb.AuditLogValues,
	IdColumn: auditpb.AuditLog_Id,
}

// _fields the fields of the logs filters match and top values count, in
// this order.
var _fields = []eventsql.Field{
	eventsql.Column(auditpb.AuditLog_Method),
	eventsql.Column(auditpb.AuditLog_UserId),
	eventsql.TypedColumn(auditpb.AuditLog_Code, dbx.Int4),
	eventsql.TypedColumn(auditpb.AuditLog_ControlPlane, dbx.Int4),
	eventsql.Column(auditpb.AuditLog_TenantId),
	eventsql.Column(auditpb.AuditLog_RemoteAddr),
	eventsql.Column(auditpb.AuditLog_UserAgent),
}

// AuditLogs the repo of the sztable.AnalyticAuditLogsEvent hypertable.
type AuditLogs struct {
	*eventreader.Reader[auditpb.AuditLog]
}

// New returns the repo of the sztable.AnalyticAuditLogsEvent hypertable, and
// of its histograms.
func New(ctx context.Context,
	appConf *settingpb.Config) (*AuditLogs, error) {
	reader, err := eventreader.New(ctx, appConf, _spec)
	if err != nil {
		return nil, err
	}

	return &AuditLogs{Reader: reader}, nil
}

// hypertable the event hypertable of the logs, kept for retention.AuditLogs.
func hypertable() timescale.Hypertable {
	ht := schema.EventHypertable(schema.AnalyticAuditLogsEvent(),
		auditpb.AuditLog_Timestamp)
	ht.Retention = retention.AuditLogs

	return ht
}
