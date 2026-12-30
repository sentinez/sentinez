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
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/table"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

// CommsNotifications the schema of the
// table.CommsNotifications table: listed per tenant, the newest
// first, and across tenants by the processes that catch up.
func CommsNotifications() dbx.Schema {
	return dbx.Schema{
		Table:     table.CommsNotifications,
		CreatedAt: commspb.Notification_MetadataCreatedAt,
		UpdatedAt: commspb.Notification_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: commspb.Notification_Id, Type: dbx.Text},
			{Name: commspb.Notification_EventTitle, Type: dbx.Text},
			{Name: commspb.Notification_EventNotiType, Type: dbx.Int4},
			{Name: commspb.Notification_EventMessage, Type: dbx.Text},
			{Name: commspb.Notification_TenantId, Type: dbx.Text},
		},
		Indexes: []dbx.Index{
			{
				Columns: []string{
					commspb.Notification_TenantId,
					commspb.Notification_MetadataCreatedAt,
				},
				Method: dbx.BTree,
			},
			{
				Column: commspb.Notification_MetadataCreatedAt,
				Method: dbx.BTree,
			},
		},
	}
}

// CommsNotificationReads the schema of the table.CommsNotificationReads
// table: one row per user and tenant, its id made of both. Kept out of All:
// the read states stay in the api server.
func CommsNotificationReads() dbx.Schema {
	return dbx.Schema{
		Table:     table.CommsNotificationReads,
		CreatedAt: commspb.NotificationRead_MetadataCreatedAt,
		UpdatedAt: commspb.NotificationRead_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: commspb.NotificationRead_Id, Type: dbx.Text},
			{Name: commspb.NotificationRead_UserId, Type: dbx.Text},
			{Name: commspb.NotificationRead_TenantId, Type: dbx.Text},
		},
	}
}
