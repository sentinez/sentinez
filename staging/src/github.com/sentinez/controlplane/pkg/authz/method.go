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

package authz

import (
	"context"
	"fmt"
	"slices"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szsecurity/perms"
	"github.com/sentinez/controlplane/pkg/auditowner"
	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// callKey is the context key of the *call.
type callKey struct{}

// call is the call being authorized.
type call struct {
	method *typepb.XMethod
	// members the memberships of the user userId, read once per call;
	// userId is empty when they were not read.
	members []*platformpb.Member
	userId  string
}

// WithMethod returns a context whose checks go by the grants of method, the
// x_method option of the called method. The authorization interceptor sets
// it: without it only the admin site passes the checks. The
// memberships are read again by each check, as a stream needs.
func WithMethod(ctx context.Context, method *typepb.XMethod) context.Context {
	return context.WithValue(ctx, callKey{}, &call{method: method})
}

// methodOf returns the method of WithMethod, nil without one: it is then
// granted to nobody.
func methodOf(ctx context.Context) *typepb.XMethod {
	if c, ok := ctx.Value(callKey{}).(*call); ok {
		return c.method
	}

	return nil
}

// RequireAny fails with PermissionDenied unless the caller may call method
// in one of its tenants at least; the checks of the service then tell
// whether it is the tenant of the call. A caller in no tenant may still
// read what any member of one may: it finds nothing.
//
// The returned context is the one of WithMethod, and keeps the memberships
// for the checks of the call.
func (a *Authorizer) RequireAny(ctx context.Context, method *typepb.XMethod,
) (context.Context, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return ctx, err
	}

	ctx = WithMethod(ctx, method)
	if auth.IsAdmin() {
		return ctx, nil
	}

	members, err := a.membersOf(ctx, auth)
	if err != nil {
		return ctx, err
	}

	if len(granted(method, members)) == 0 &&
		(len(members) != 0 || !anyMemberReads(method)) {
		recordOnly(ctx, members)
		return ctx, szerror.StatusForbiddenF(
			"access denied: no role allows the call")
	}

	return context.WithValue(ctx, callKey{}, &call{
		method: method, members: members, userId: auth.GetUserId(),
	}), nil
}

// anyMemberReads reports whether method reads what the lowest role of a
// tenant may: what belongs to the tenants, which the service scopes to those
// of the caller. What needs a higher role is not for a caller in none.
func anyMemberReads(method *typepb.XMethod) bool {
	return method.GetPermission() == typepb.Permission_PERMISSION_READ &&
		slices.Contains(method.GetRoles(), typepb.Role_ROLE_ASSOCIATE)
}

// recordOnly records the tenant of members as the owner of the denied call,
// when they are all of one: the request may not tell it.
func recordOnly(ctx context.Context, members []*platformpb.Member) {
	if len(members) == 1 {
		auditowner.Set(ctx, members[0].GetTenantId(), "")
	}
}

// granted returns the members method is granted to.
func granted(method *typepb.XMethod, members []*platformpb.Member,
) []*platformpb.Member {
	var allowed []*platformpb.Member
	for _, member := range members {
		err := perms.AllowMember(
			method, member.GetRoles(), member.GetPartnerAccess())
		if err == nil {
			allowed = append(allowed, member)
		}
	}

	return allowed
}

// membersOf returns the memberships of the caller, the ones RequireAny read
// if any.
func (a *Authorizer) membersOf(ctx context.Context, auth *headers.Auth,
) ([]*platformpb.Member, error) {
	userId, err := auth.RequireUser()
	if err != nil {
		return nil, err
	}

	if members, ok := readMembers(ctx, userId); ok {
		return members, nil
	}

	return a.listMembers(ctx, &platformpb.ListMemberRequest{UserId: userId})
}

// membersIn is membersOf for the memberships that act in one tenant.
func (a *Authorizer) membersIn(ctx context.Context, auth *headers.Auth,
	tenantId string) ([]*platformpb.Member, error) {

	userId, err := auth.RequireUser()
	if err != nil {
		return nil, err
	}

	members, ok := readMembers(ctx, userId)
	if !ok {
		return a.listMembers(ctx, &platformpb.ListMemberRequest{
			TenantIds: []string{tenantId, SentinezTenantId},
			UserId:    userId,
		})
	}

	var in []*platformpb.Member
	for _, member := range members {
		if reaches(member, tenantId) {
			in = append(in, member)
		}
	}

	return in, nil
}

// readMembers returns the memberships RequireAny read for userId, false
// when it did not.
func readMembers(ctx context.Context, userId string,
) ([]*platformpb.Member, bool) {
	c, ok := ctx.Value(callKey{}).(*call)
	if !ok || c.userId == "" || c.userId != userId {
		return nil, false
	}

	return c.members, true
}

// listMembers returns the members of req with the roles they have (RolesIn):
// every check reads them here.
func (a *Authorizer) listMembers(ctx context.Context,
	req *platformpb.ListMemberRequest) ([]*platformpb.Member, error) {

	resp, err := a.members.List(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	return withRolesIn(resp.GetMembers()), nil
}

func tenantsOf(members []*platformpb.Member) []string {
	tenantIds := make([]string, 0, len(members))
	for _, member := range members {
		tenantIds = append(tenantIds, member.GetTenantId())
	}

	return tenantIds
}
