// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package sz

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sentinez/common/szsecurity/perms"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/compiler/protogen"
)

var (
	errRoleless = errors.New(
		"the portal reaches it: set either roles or no_role")
	errUnreachable = errors.New(
		"no member reaches it: roles, no_role and feature have no effect")
	errNoPermission = errors.New("roles need a permission")
	errStray        = errors.New("permission and feature need roles")
	errPartner      = errors.New(
		"ROLE_PARTNER is granted by feature, not by roles")
	errRoleGap = errors.New(
		"roles must hold every role above the lowest one, once")
	errAssociateWrites = errors.New("ROLE_ASSOCIATE never writes")
)

// CheckRoles returns an error for each method of file whose x_method does
// not say, or not soundly, which members may call it.
func CheckRoles(file *protogen.File) error {
	var errs []error
	for _, service := range file.Services {
		for _, method := range service.Methods {
			if err := roleError(getXMethod(method)); err != nil {
				errs = append(errs,
					fmt.Errorf("%s: %w", method.Desc.FullName(), err))
			}
		}
	}

	return errors.Join(errs...)
}

// roleError the error of the grants of xmethod, nil when they are sound.
func roleError(xmethod *typepb.XMethod) error {
	hasRoles := len(xmethod.GetRoles()) != 0
	extra := xmethod.GetPermission() != 0 || xmethod.GetFeature() != 0

	switch {
	case !portalReaches(xmethod):
		if hasRoles || extra || xmethod.GetNoRole() {
			return errUnreachable
		}

		return nil
	case hasRoles == xmethod.GetNoRole():
		return errRoleless
	case !hasRoles:
		if extra {
			return errStray
		}

		return nil
	default:
		return grantError(xmethod)
	}
}

// grantError the error of the roles of xmethod, which has some.
func grantError(xmethod *typepb.XMethod) error {
	roles := xmethod.GetRoles()

	switch {
	case xmethod.GetPermission() == 0:
		return errNoPermission
	case slices.Contains(roles, typepb.Role_ROLE_PARTNER):
		return errPartner
	case !closed(roles):
		return errRoleGap
	case xmethod.GetPermission() == typepb.Permission_PERMISSION_WRITE &&
		slices.Contains(roles, typepb.Role_ROLE_ASSOCIATE):
		return errAssociateWrites
	default:
		return nil
	}
}

// closed reports whether roles are the highest ones, without a gap nor a
// duplicate, in any order.
func closed(roles []typepb.Role) bool {
	ranked := slices.SortedFunc(slices.Values(roles),
		func(a, b typepb.Role) int { return perms.Rank(b) - perms.Rank(a) })

	top := perms.Rank(typepb.Role_ROLE_SUPER_ADMIN)
	for i, role := range ranked {
		if perms.Rank(role) != top-i {
			return false
		}
	}

	return true
}

// portalReaches reports whether a caller of the portal site may call
// the method, so that its roles matter.
func portalReaches(xmethod *typepb.XMethod) bool {
	if xmethod.GetPublic() {
		return false
	}

	sites := xmethod.GetSite()

	return xmethod.GetIgnoreSite() || len(sites) == 0 ||
		slices.Contains(sites, typepb.Site_SITE_PORTAL)
}
