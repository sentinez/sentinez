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
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/sztable"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
)

// DeliveryTrafficRules the schema of the sztable.DeliveryTrafficRules
// table.
func DeliveryTrafficRules() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.DeliveryTrafficRules,
		CreatedAt: deliverypb.TrafficRule_OwnerCreatedAt,
		UpdatedAt: deliverypb.TrafficRule_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: deliverypb.TrafficRule_Id, Type: dbx.Text},
			{Name: deliverypb.TrafficRule_Name, Type: dbx.Text},
			{Name: deliverypb.TrafficRule_Description, Type: dbx.Text},
			{Name: deliverypb.TrafficRule_Expr, Type: dbx.JSONB},
			{Name: deliverypb.TrafficRule_Status, Type: dbx.Int4},
			{Name: deliverypb.TrafficRule_Priority, Type: dbx.Int4},
			{Name: deliverypb.TrafficRule_Action, Type: dbx.Int4},
			{Name: deliverypb.TrafficRule_ActionParams, Type: dbx.JSONB},
			{Name: deliverypb.TrafficRule_OwnerResourceId, Type: dbx.Text},
			{Name: deliverypb.TrafficRule_OwnerTenantId, Type: dbx.Text},
		},
	}
}

// DeliveryCDNRules the schema of the sztable.DeliveryCDNRules table.
func DeliveryCDNRules() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.DeliveryCDNRules,
		CreatedAt: deliverypb.CDNRule_OwnerCreatedAt,
		UpdatedAt: deliverypb.CDNRule_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: deliverypb.CDNRule_Id, Type: dbx.Text},
			{Name: deliverypb.CDNRule_Name, Type: dbx.Text},
			{Name: deliverypb.CDNRule_Description, Type: dbx.Text},
			{Name: deliverypb.CDNRule_Expr, Type: dbx.JSONB},
			{Name: deliverypb.CDNRule_Status, Type: dbx.Int4},
			{Name: deliverypb.CDNRule_Priority, Type: dbx.Int4},
			{Name: deliverypb.CDNRule_OwnerResourceId, Type: dbx.Text},
			{Name: deliverypb.CDNRule_OwnerTenantId, Type: dbx.Text},
		},
	}
}

// DeliveryWaitingRoomRules the schema of the
// sztable.DeliveryWaitingRoomRules table.
func DeliveryWaitingRoomRules() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.DeliveryWaitingRoomRules,
		CreatedAt: deliverypb.WaitingRoomRule_OwnerCreatedAt,
		UpdatedAt: deliverypb.WaitingRoomRule_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: deliverypb.WaitingRoomRule_Id, Type: dbx.Text},
			{Name: deliverypb.WaitingRoomRule_Name, Type: dbx.Text},
			{Name: deliverypb.WaitingRoomRule_Description, Type: dbx.Text},
			{Name: deliverypb.WaitingRoomRule_Expr, Type: dbx.JSONB},
			{Name: deliverypb.WaitingRoomRule_Status, Type: dbx.Int4},
			{Name: deliverypb.WaitingRoomRule_Priority, Type: dbx.Int4},
			{Name: deliverypb.WaitingRoomRule_MaxConcurrent, Type: dbx.Int8},
			{
				Name: deliverypb.WaitingRoomRule_SessionDuration,
				Type: dbx.Text,
			},
			{
				Name: deliverypb.WaitingRoomRule_RefreshInterval,
				Type: dbx.Text,
			},
			{Name: deliverypb.WaitingRoomRule_Message, Type: dbx.Text},
			{
				Name: deliverypb.WaitingRoomRule_OwnerResourceId,
				Type: dbx.Text,
			},
			{Name: deliverypb.WaitingRoomRule_OwnerTenantId, Type: dbx.Text},
		},
	}
}
