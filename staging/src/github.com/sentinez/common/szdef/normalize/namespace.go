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

package normalize

import (
	"strings"

	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// Namespace is the namespace the edge keys the setting of a resource by:
// its namespace, lower case, else its domain as ResourceDomain gives it
// (the resources stored before namespace).
func Namespace(namespace, domain string) string {
	if namespace != "" {
		return NamespaceLabel(namespace)
	}

	return ResourceDomain(domain)
}

// NamespaceLabel is the namespace label as the edge keys it: lower case.
func NamespaceLabel(namespace string) string {
	return strings.ToLower(namespace)
}

// UnderEdgeDomain reports whether domain is the internal domain base
// (SZ_EDGE_DOMAIN) or under it, where the names belong to the namespaces
// (<namespace>.<SZ_EDGE_DOMAIN>): never without a base.
func UnderEdgeDomain(domain, base string) bool {
	base = ResourceDomain(base)
	if base == "" {
		return false
	}

	domain = ResourceDomain(domain)

	return domain == base || strings.HasSuffix(domain, "."+base)
}

// ResourceNamespace is the Namespace of the edge resource res.
func ResourceNamespace(res *edgepb.Resource) string {
	return Namespace(res.GetNamespace(), res.GetDomain())
}

// TenantNamespace is the Namespace of the tenant resource res.
func TenantNamespace(res *platformpb.Resource) string {
	return Namespace(res.GetNamespace(), res.GetDomain())
}
