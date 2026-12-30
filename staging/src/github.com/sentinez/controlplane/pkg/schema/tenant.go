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
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

// Tenants the schema of the table.Tenants table.
func Tenants() dbx.Schema {
	return dbx.Schema{
		Table:     table.Tenants,
		CreatedAt: platformpb.Tenant_MetadataCreatedAt,
		UpdatedAt: platformpb.Tenant_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: platformpb.Tenant_Id, Type: dbx.Text},
			{Name: platformpb.Tenant_Name, Type: dbx.Text},
			{Name: platformpb.Tenant_Description, Type: dbx.Text},
			{Name: platformpb.Tenant_Plan, Type: dbx.Int4},
		},
	}
}

// PlatformMembers the schema of the table.PlatformMembers table.
func PlatformMembers() dbx.Schema {
	return dbx.Schema{
		Table:     table.PlatformMembers,
		CreatedAt: platformpb.Member_MetadataCreatedAt,
		UpdatedAt: platformpb.Member_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: platformpb.Member_Id, Type: dbx.Text},
			{Name: platformpb.Member_UserId, Type: dbx.Text},
			{Name: platformpb.Member_TenantId, Type: dbx.Text},
			{Name: platformpb.Member_Roles, Type: dbx.IntArr},
			{Name: platformpb.Member_PartnerAccess, Type: dbx.JSONB},
		},
	}
}

// PlatformResources the schema of the table.PlatformResources table.
func PlatformResources() dbx.Schema {
	return dbx.Schema{
		Table:     table.PlatformResources,
		CreatedAt: platformpb.Resource_MetadataCreatedAt,
		UpdatedAt: platformpb.Resource_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: platformpb.Resource_Id, Type: dbx.Text},
			{Name: platformpb.Resource_Name, Type: dbx.Text},
			{Name: platformpb.Resource_Domain, Type: dbx.Text},
			{Name: platformpb.Resource_Locations, Type: dbx.JSONB},
			{Name: platformpb.Resource_TenantId, Type: dbx.Text},
			{Name: platformpb.Resource_Status, Type: dbx.Int4},
			{Name: platformpb.Resource_TlsMode, Type: dbx.Int4},
			{Name: platformpb.Resource_Namespace, Type: dbx.Text},
		},
		Indexes: resourceIndexes(),
	}
}

// PlatformCaCertificates the schema of the table.PlatformCaCertificates
// table. The pem and private_key columns hold sealed values.
func PlatformCaCertificates() dbx.Schema {
	return dbx.Schema{
		Table:     table.PlatformCaCertificates,
		CreatedAt: platformpb.CaCertificate_OwnerCreatedAt,
		UpdatedAt: platformpb.CaCertificate_OwnerUpdatedAt,
		Columns:   caCertificateColumns(),
		// The duplicate check looks a fingerprint up within a resource.
		Indexes: []dbx.Index{{
			Columns: []string{
				platformpb.CaCertificate_OwnerResourceId,
				platformpb.CaCertificate_FingerprintSha256,
			},
			Method: dbx.BTree,
		}},
	}
}

func caCertificateColumns() []dbx.Column {
	return []dbx.Column{
		{Name: platformpb.CaCertificate_Id, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Name, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Description, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Usage, Type: dbx.Int4},
		{Name: platformpb.CaCertificate_Status, Type: dbx.Int4},
		{Name: platformpb.CaCertificate_Pem, Type: dbx.Text},
		{Name: platformpb.CaCertificate_PrivateKey, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Subject, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Issuer, Type: dbx.Text},
		{Name: platformpb.CaCertificate_Provider, Type: dbx.Text},
		{Name: platformpb.CaCertificate_SerialNumber, Type: dbx.Text},
		{
			Name: platformpb.CaCertificate_FingerprintSha256,
			Type: dbx.Text,
		},
		{Name: platformpb.CaCertificate_NotBefore, Type: dbx.Timestamp},
		{Name: platformpb.CaCertificate_NotAfter, Type: dbx.Timestamp},
		{Name: platformpb.CaCertificate_SelfSigned, Type: dbx.Bool},
		{
			Name: platformpb.CaCertificate_OwnerResourceId,
			Type: dbx.Text,
		},
		{Name: platformpb.CaCertificate_OwnerTenantId, Type: dbx.Text},
	}
}

// PlatformEdgeClusters the schema of the table.PlatformEdgeClusters table.
func PlatformEdgeClusters() dbx.Schema {
	return dbx.Schema{
		Table:     table.PlatformEdgeClusters,
		CreatedAt: platformpb.EdgeCluster_MetadataCreatedAt,
		UpdatedAt: platformpb.EdgeCluster_MetadataUpdatedAt,
		Columns: []dbx.Column{
			{Name: platformpb.EdgeCluster_Id, Type: dbx.Text},
			{Name: platformpb.EdgeCluster_Name, Type: dbx.Text},
			{Name: platformpb.EdgeCluster_Region, Type: dbx.Int4},
			{Name: platformpb.EdgeCluster_City, Type: dbx.Text},
			{Name: platformpb.EdgeCluster_Country, Type: dbx.Text},
			{Name: platformpb.EdgeCluster_Status, Type: dbx.Int4},
			{Name: platformpb.EdgeCluster_Nodes, Type: dbx.Int4},
			{Name: platformpb.EdgeCluster_Anycast, Type: dbx.TextArr},
		},
	}
}

// PlatformDomainRoutes the schema of the table.PlatformDomainRoutes table:
// a row per resource, its id derived from the resource id.
func PlatformDomainRoutes() dbx.Schema {
	return dbx.Schema{
		Table:     table.PlatformDomainRoutes,
		CreatedAt: platformpb.DomainRoute_OwnerCreatedAt,
		UpdatedAt: platformpb.DomainRoute_OwnerUpdatedAt,
		Columns: []dbx.Column{
			{Name: platformpb.DomainRoute_Id, Type: dbx.Text},
			{Name: platformpb.DomainRoute_Policy, Type: dbx.Int4},
			{Name: platformpb.DomainRoute_Targets, Type: dbx.JSONB},
			{Name: platformpb.DomainRoute_OwnerResourceId, Type: dbx.Text},
			{Name: platformpb.DomainRoute_OwnerTenantId, Type: dbx.Text},
		},
		// ListDomainRoute looks the routes up by resource.
		Indexes: []dbx.Index{{
			Column: platformpb.DomainRoute_OwnerResourceId,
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
		{Column: platformpb.Resource_Namespace, Method: dbx.BTree},
		{
			Column: platformpb.Resource_Namespace,
			Method: dbx.BTree,
			Unique: true,
			Where:  platformpb.Resource_Namespace + " <> ''",
		},
	}
}
