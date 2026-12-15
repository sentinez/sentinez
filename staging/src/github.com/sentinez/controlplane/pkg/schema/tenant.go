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
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
)

// Tenants the schema of the sztable.Tenants table.
func Tenants() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.Tenants,
		CreatedAt: consolepb.Tenant_MetadataCreatedAt,
		UpdatedAt: consolepb.Tenant_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: consolepb.Tenant_Id, Type: dbx.Text},
			{Name: consolepb.Tenant_Name, Type: dbx.Text},
			{Name: consolepb.Tenant_Description, Type: dbx.Text},
			{Name: consolepb.Tenant_Plan, Type: dbx.Int4},
		},
	}
}

// ConsoleMembers the schema of the sztable.ConsoleMembers table.
func ConsoleMembers() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.ConsoleMembers,
		CreatedAt: consolepb.Member_MetadataCreatedAt,
		UpdatedAt: consolepb.Member_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: consolepb.Member_Id, Type: dbx.Text},
			{Name: consolepb.Member_UserId, Type: dbx.Text},
			{Name: consolepb.Member_TenantId, Type: dbx.Text},
			{Name: consolepb.Member_Roles, Type: dbx.IntArr},
		},
	}
}

// ConsoleResources the schema of the sztable.ConsoleResources table.
func ConsoleResources() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.ConsoleResources,
		CreatedAt: consolepb.Resource_MetadataCreatedAt,
		UpdatedAt: consolepb.Resource_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: consolepb.Resource_Id, Type: dbx.Text},
			{Name: consolepb.Resource_Name, Type: dbx.Text},
			{Name: consolepb.Resource_Domain, Type: dbx.Text},
			{Name: consolepb.Resource_Locations, Type: dbx.JSONB},
			{Name: consolepb.Resource_TenantId, Type: dbx.Text},
			{Name: consolepb.Resource_Status, Type: dbx.Int4},
			{Name: consolepb.Resource_TlsMode, Type: dbx.Int4},
			{Name: consolepb.Resource_Namespace, Type: dbx.Text},
			{Name: consolepb.Resource_TrafficControl, Type: dbx.JSONB},
		},
		Indexes: resourceIndexes(),
	}
}

// ConsoleCaCertificates the schema of the sztable.ConsoleCaCertificates
// table. The pem and private_key columns hold sealed values.
func ConsoleCaCertificates() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.ConsoleCaCertificates,
		CreatedAt: consolepb.CaCertificate_OwnerCreatedAt,
		UpdatedAt: consolepb.CaCertificate_OwnerUpdatedAt,
		Columns:   caCertificateColumns(),
		// The duplicate check looks a fingerprint up within a resource.
		Indexes: []dbx.Index{{
			Columns: []string{
				consolepb.CaCertificate_OwnerResourceId,
				consolepb.CaCertificate_FingerprintSha256,
			},
			Method: dbx.BTree,
		}},
	}
}

func caCertificateColumns() []dbx.Column {
	return []dbx.Column{
		{Name: consolepb.CaCertificate_Id, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Name, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Description, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Usage, Type: dbx.Int4},
		{Name: consolepb.CaCertificate_Status, Type: dbx.Int4},
		{Name: consolepb.CaCertificate_Pem, Type: dbx.Text},
		{Name: consolepb.CaCertificate_PrivateKey, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Subject, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Issuer, Type: dbx.Text},
		{Name: consolepb.CaCertificate_Provider, Type: dbx.Text},
		{Name: consolepb.CaCertificate_SerialNumber, Type: dbx.Text},
		{
			Name: consolepb.CaCertificate_FingerprintSha256,
			Type: dbx.Text,
		},
		{Name: consolepb.CaCertificate_NotBefore, Type: dbx.Timestamp},
		{Name: consolepb.CaCertificate_NotAfter, Type: dbx.Timestamp},
		{Name: consolepb.CaCertificate_SelfSigned, Type: dbx.Bool},
		{
			Name: consolepb.CaCertificate_OwnerResourceId,
			Type: dbx.Text,
		},
		{Name: consolepb.CaCertificate_OwnerTenantId, Type: dbx.Text},
	}
}

// ConsoleEdgeClusters the schema of the sztable.ConsoleEdgeClusters table.
func ConsoleEdgeClusters() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.ConsoleEdgeClusters,
		CreatedAt: consolepb.EdgeCluster_MetadataCreatedAt,
		UpdatedAt: consolepb.EdgeCluster_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: consolepb.EdgeCluster_Id, Type: dbx.Text},
			{Name: consolepb.EdgeCluster_Name, Type: dbx.Text},
			{Name: consolepb.EdgeCluster_Region, Type: dbx.Int4},
			{Name: consolepb.EdgeCluster_City, Type: dbx.Text},
			{Name: consolepb.EdgeCluster_Country, Type: dbx.Text},
			{Name: consolepb.EdgeCluster_Status, Type: dbx.Int4},
			{Name: consolepb.EdgeCluster_Nodes, Type: dbx.Int4},
			{Name: consolepb.EdgeCluster_Anycast, Type: dbx.TextArr},
		},
	}
}

// ConsoleDomainRoutes the schema of the sztable.ConsoleDomainRoutes table:
// a row per resource, its id derived from the resource id.
func ConsoleDomainRoutes() dbx.Schema {
	return dbx.Schema{
		Table:     sztable.ConsoleDomainRoutes,
		CreatedAt: consolepb.DomainRoute_OwnerCreatedAt,
		UpdatedAt: consolepb.DomainRoute_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: consolepb.DomainRoute_Id, Type: dbx.Text},
			{Name: consolepb.DomainRoute_Policy, Type: dbx.Int4},
			{Name: consolepb.DomainRoute_Targets, Type: dbx.JSONB},
			{Name: consolepb.DomainRoute_OwnerResourceId, Type: dbx.Text},
			{Name: consolepb.DomainRoute_OwnerTenantId, Type: dbx.Text},
		},
		// ListDomainRoute looks the routes up by resource.
		Indexes: []dbx.Index{{
			Column: consolepb.DomainRoute_OwnerResourceId,
			Method: dbx.BTree,
		}},
	}
}

// resourceIndexes a namespace is looked up when claimed and by
// GetResourceByDomain, through the plain index: a prepared lookup by a
// parameter cannot use the partial one. The edge serves one resource per
// namespace, which the unique one keeps.
func resourceIndexes() []dbx.Index {
	return []dbx.Index{
		{Column: consolepb.Resource_Namespace, Method: dbx.BTree},
		{
			Column: consolepb.Resource_Namespace,
			Method: dbx.BTree,
			Unique: true,
			Where:  consolepb.Resource_Namespace + " <> ''",
		},
	}
}
