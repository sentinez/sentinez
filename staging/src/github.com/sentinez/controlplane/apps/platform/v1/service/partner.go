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

package platformsvc

import (
	"slices"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szsecurity/perms"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var (
	errPartnerRole = szerror.StatusInvalidArgumentF(
		"ROLE_PARTNER can not be combined with another role")
	errPartnerAccess = szerror.StatusInvalidArgumentF(
		"partner_access is only for ROLE_PARTNER")
)

// checkPartner fails with InvalidArgument unless roles and the partner
// access asked with them go together: an integration is a partner and
// nothing else, only a partner has an access, and each feature is named
// once with permissions some method needs.
func checkPartner(roles []typepb.Role, access *typepb.PartnerAccess) error {
	partner := slices.Contains(roles, typepb.Role_ROLE_PARTNER)
	if partner && len(roles) != 1 {
		return errPartnerRole
	}

	if !partner && access != nil {
		return errPartnerAccess
	}

	seen := make(map[typepb.Feature]struct{}, len(access.GetGrants()))
	for _, grant := range access.GetGrants() {
		feature := grant.GetFeature()
		if _, ok := seen[feature]; ok {
			return szerror.StatusInvalidArgumentF(
				"%s is granted twice", feature)
		}
		seen[feature] = struct{}{}

		for _, permission := range grant.GetPermissions() {
			if !perms.Grantable(feature, permission) {
				return szerror.StatusInvalidArgumentF(
					"%s has no method for %s", feature, permission)
			}
		}
	}

	return nil
}

// accessAfter returns the access of a member once it has roles: the one
// asked, else the one it had while it stays a partner. Another role drops
// it, so that it does not come back with the partner role.
func accessAfter(roles []typepb.Role,
	asked, had *typepb.PartnerAccess) *typepb.PartnerAccess {

	if !slices.Contains(roles, typepb.Role_ROLE_PARTNER) {
		return nil
	}

	if asked != nil {
		return asked
	}

	return had
}
