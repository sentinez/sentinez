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
	"github.com/sentinez/pkg/sztable"
	trafficpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/traffic/v1"
)

// TrafficTrafficRules the schema of the sztable.TrafficTrafficRules
// table.
func TrafficTrafficRules() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.TrafficTrafficRules,
		CreatedAt: trafficpb.TrafficRule_OwnerCreatedAt,
		UpdatedAt: trafficpb.TrafficRule_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: trafficpb.TrafficRule_Id, Type: dbx.Text},
			{Name: trafficpb.TrafficRule_Name, Type: dbx.Text},
			{Name: trafficpb.TrafficRule_Description, Type: dbx.Text},
			{Name: trafficpb.TrafficRule_Expr, Type: dbx.JSONB},
			{Name: trafficpb.TrafficRule_Status, Type: dbx.Int4},
			{Name: trafficpb.TrafficRule_Priority, Type: dbx.Int4},
			{Name: trafficpb.TrafficRule_Action, Type: dbx.Int4},
			{Name: trafficpb.TrafficRule_ActionParams, Type: dbx.JSONB},
			{Name: trafficpb.TrafficRule_OwnerResourceId, Type: dbx.Text},
			{Name: trafficpb.TrafficRule_OwnerTenantId, Type: dbx.Text},
		},
	}
}
