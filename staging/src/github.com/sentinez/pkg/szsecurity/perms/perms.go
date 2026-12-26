// Copyright 2025 Duc-Hung Ho.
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

package perms

import (
	"errors"
	"slices"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Allow checks if a caller of site may call the method.
// The logic follows:
//   - If method is nil, access is allowed.
//   - If method.Public or method.IgnoreSite is true, access is allowed.
//   - If method.Site is empty, access is allowed.
//   - If site is one of method.Site, access is allowed.
//   - Otherwise, access is denied.
func Allow(method *typepb.XMethod, site typepb.Site) error {
	if method == nil {
		return nil
	}

	if method.Public || method.IgnoreSite {
		return nil
	}

	if len(method.GetSite()) == 0 {
		return nil
	}

	if slices.Contains(method.GetSite(), site) {
		return nil
	}

	return errors.New("access denied: site not allowed")
}

var (
	errUndeclared = errors.New("access denied: the method declares no role")
	errRole       = errors.New("access denied: role not allowed")
)

// AllowMember checks if a member of a tenant may use the method there:
//   - a method marked no_role is open to anyone;
//   - one of its roles is in method.roles;
//   - or it is a partner, and access switches on the feature of the method
//     with the permission of the method. A method without a feature is
//     never open to a partner.
//
// A method that says neither, or a nil one, is denied.
func AllowMember(method *typepb.XMethod, roles []typepb.Role,
	access *typepb.PartnerAccess) error {

	if method.GetNoRole() {
		return nil
	}

	if len(method.GetRoles()) == 0 {
		return errUndeclared
	}

	for _, role := range roles {
		if role == typepb.Role_ROLE_PARTNER {
			if switchedOn(method, access) {
				return nil
			}

			continue
		}

		if slices.Contains(method.GetRoles(), role) {
			return nil
		}
	}

	return errRole
}

// switchedOn reports whether access holds the feature of method with its
// permission.
func switchedOn(method *typepb.XMethod, access *typepb.PartnerAccess) bool {
	feature, permission := method.GetFeature(), method.GetPermission()
	if feature == typepb.Feature_FEATURE_UNSPECIFIED ||
		permission == typepb.Permission_PERMISSION_UNSPECIFIED {
		return false
	}

	return slices.ContainsFunc(access.GetGrants(),
		func(g *typepb.FeatureGrant) bool {
			return g.GetFeature() == feature &&
				slices.Contains(g.GetPermissions(), permission)
		})
}

// _writable the features some method of which writes; every feature reads.
var _writable = []typepb.Feature{
	typepb.Feature_FEATURE_PLAT_RESOURCE,
	typepb.Feature_FEATURE_PLAT_CERTIFICATE,
	typepb.Feature_FEATURE_SEC_RULE,
	typepb.Feature_FEATURE_DLV_RULE,
	typepb.Feature_FEATURE_ANA_DASHBOARD,
}

// Grantable reports whether permission on feature opens a method to a
// partner, so that switching it on has an effect.
func Grantable(feature typepb.Feature, permission typepb.Permission) bool {
	if feature == typepb.Feature_FEATURE_UNSPECIFIED {
		return false
	}

	switch permission {
	case typepb.Permission_PERMISSION_READ:
		return true
	case typepb.Permission_PERMISSION_WRITE:
		return slices.Contains(_writable, feature)
	default:
		return false
	}
}

// Rank orders the roles: the higher, the more the role can do. An unknown
// role ranks 0.
func Rank(role typepb.Role) int {
	switch role {
	case typepb.Role_ROLE_SUPER_ADMIN:
		return 6
	case typepb.Role_ROLE_ADMIN:
		return 5
	case typepb.Role_ROLE_LEADER:
		return 4
	case typepb.Role_ROLE_MEMBER:
		return 3
	case typepb.Role_ROLE_ASSOCIATE:
		return 2
	case typepb.Role_ROLE_PARTNER:
		return 1
	default:
		return 0
	}
}

// RankOf returns the highest rank of roles.
func RankOf(roles []typepb.Role) int {
	best := 0
	for _, role := range roles {
		best = max(best, Rank(role))
	}

	return best
}
