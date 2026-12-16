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

// Package auditlogsrepo stores the observepb.AuditLog records consumed from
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
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _spec the reader of the logs: their histogram is split by grpc code.
var _spec = eventreader.Spec[observepb.AuditLog]{
	Hypertable: hypertable(),
	Key:        observepb.AuditLog_Code,
	Columns: eventsql.Columns{
		RequestId:   observepb.AuditLog_Id,
		ResourceId:  observepb.AuditLog_ResourceId,
		TenantId:    observepb.AuditLog_TenantId,
		MatchedTime: observepb.AuditLog_Timestamp,
		Fields:      _fields,
	},
	Select:   observepb.AuditLogColumns(),
	Scan:     observepb.ScanAuditLog[dbx.Rows],
	ScanOne:  observepb.ScanOneAuditLog[dbx.Row],
	Values:   observepb.AuditLogValues,
	IdColumn: observepb.AuditLog_Id,
}

// _fields the fields of the logs filters match and top values count, in
// this order.
var _fields = []eventsql.Field{
	eventsql.Column(observepb.AuditLog_Method),
	eventsql.Column(observepb.AuditLog_UserId),
	eventsql.TypedColumn(observepb.AuditLog_Code, dbx.Int4),
	eventsql.TypedColumn(observepb.AuditLog_ControlPlane, dbx.Int4),
	eventsql.Column(observepb.AuditLog_TenantId),
	eventsql.Column(observepb.AuditLog_RemoteAddr),
	eventsql.Column(observepb.AuditLog_UserAgent),
}

// AuditLogs the repo of the sztable.AnalyticAuditLogsEvent hypertable.
type AuditLogs struct {
	*eventreader.Reader[observepb.AuditLog]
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
		observepb.AuditLog_Timestamp)
	ht.Retention = retention.AuditLogs

	return ht
}
