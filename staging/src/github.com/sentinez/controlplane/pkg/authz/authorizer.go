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

// Package authz checks what the caller of a control plane method may
// reach: its tenants and resources, by role. A check records the tenant
// and the resource it looks at as the owner of the call, for its audit log
// (see auditowner).
package authz

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szsecurity/perms"
	"github.com/sentinez/controlplane/pkg/auditowner"
	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

const (
	// Manage is the least role that manages a tenant: a tenant always keeps
	// a member with it.
	Manage = typepb.Role_ROLE_ADMIN
	// Billing is the least role that changes the plan of a tenant, which is
	// what the tenant pays for.
	Billing = typepb.Role_ROLE_SUPER_ADMIN
)

// MemberLister lists the members of the tenants.
type MemberLister interface {
	List(ctx context.Context, req *platformpb.ListMemberRequest,
	) (*platformpb.ListMemberResponse, error)
}

// ResourceReader reads the resources of the tenants.
type ResourceReader interface {
	Get(ctx context.Context, id string) (*platformpb.Resource, error)
	List(ctx context.Context, req *platformpb.ListResourceRequest,
	) (*platformpb.ListResourceResponse, error)
}

// Scope is what a list call may look at.
type Scope struct {
	// Ids filter the call; empty means it needs no filter.
	Ids []string
	// None is true when the caller may look at nothing: the call must not
	// run, as an empty filter would match everything.
	None bool
}

// Authorizer decides what a signed-in caller may do in the tenants.
//
// The admin site may do anything. Any other caller acts through
// its memberships: the x_method option of the called method (see
// [WithMethod]) says which roles, and which partners, may call it. They are
// read from the database on every call, so a change applies at once.
type Authorizer struct {
	members   MemberLister
	resources ResourceReader
}

// New returns an Authorizer reading the memberships from members and the
// resources from resources.
func New(members MemberLister, resources ResourceReader) *Authorizer {
	return &Authorizer{members: members, resources: resources}
}

// errNotMember is the caller outside a tenant. The public methods turn it
// into the NotFound of what the caller asked for.
var errNotMember = errors.New("not a member of the tenant")

// RequireTenant fails unless the caller may call the method in the tenant.
// A caller outside the tenant gets NotFound, so that it learns nothing of
// the tenant; one inside it that may not gets PermissionDenied.
func (a *Authorizer) RequireTenant(ctx context.Context,
	tenantId string) error {

	return a.RequireTenantRole(ctx, tenantId, typepb.Role_ROLE_UNSPECIFIED)
}

// RequireTenantRole is RequireTenant that also needs at least role least,
// for what depends on the request and not only on the method.
func (a *Authorizer) RequireTenantRole(ctx context.Context, tenantId string,
	least typepb.Role) error {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	rank, err := a.rankIn(ctx, auth, tenantId)
	if err != nil {
		return notFoundTenant(err, tenantId)
	}

	if rank < perms.Rank(least) {
		return szerror.StatusForbiddenF(
			"role %s is required in tenant %s", least, tenantId)
	}

	return nil
}

// rankIn is RequireTenant that also returns the rank of the caller in the
// tenant, and errNotMember outside it; the admin site ranks above
// every role.
func (a *Authorizer) rankIn(ctx context.Context, auth *headers.Auth,
	tenantId string) (int, error) {

	auditowner.Set(ctx, tenantId, "")
	if auth.IsAdmin() {
		return perms.Rank(typepb.Role_ROLE_SUPER_ADMIN), nil
	}

	members, err := a.membersIn(ctx, auth, tenantId)
	if err != nil {
		return 0, err
	}

	if len(members) == 0 {
		return 0, errNotMember
	}

	if len(granted(methodOf(ctx), members)) == 0 {
		return 0, szerror.StatusForbiddenF(
			"the role in tenant %s does not allow the call", tenantId)
	}

	rank := 0
	for _, member := range members {
		rank = max(rank, perms.RankOf(member.GetRoles()))
	}

	return rank, nil
}

// RequireResource fails unless the caller may call the method in the tenant
// of the resource, and returns the resource. A caller outside the tenant
// gets NotFound.
func (a *Authorizer) RequireResource(ctx context.Context,
	resourceId string) (*platformpb.Resource, error) {

	auditowner.Set(ctx, "", resourceId)
	resource, err := a.resources.Get(ctx, resourceId)
	if szerror.IsNotFound(err) {
		return nil, notFoundResource(resourceId)
	}
	if err != nil {
		return nil, fmt.Errorf("resource.Get: %w", err)
	}

	if err = a.RequireResourceOf(ctx, resource); err != nil {
		return nil, err
	}

	return resource, nil
}

// RequireResourceOf is RequireResource for a resource already read. The
// error of a caller outside the tenant does not name the tenant.
func (a *Authorizer) RequireResourceOf(ctx context.Context,
	resource *platformpb.Resource) error {

	auditowner.Set(ctx, "", resource.GetId())
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	_, err = a.rankIn(ctx, auth, resource.GetTenantId())
	if errors.Is(err, errNotMember) {
		return notFoundResource(resource.GetId())
	}

	return err
}

// RequireOwner fails unless the caller may call the method in the tenant of
// the resource of owner. The admin site passes even when the
// resource is gone.
func (a *Authorizer) RequireOwner(ctx context.Context,
	owner *typepb.Owner) error {

	auditowner.Set(ctx, owner.GetTenantId(), owner.GetResourceId())
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	if auth.IsAdmin() {
		return nil
	}

	_, err = a.RequireResource(ctx, owner.GetResourceId())

	return err
}

// RequireGrant fails unless the caller may give roles to a member of the
// tenant: it may call the method there, and may not give a role above its
// own nor the super admin role, which only the admin site gives.
func (a *Authorizer) RequireGrant(ctx context.Context, tenantId string,
	roles []typepb.Role) error {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	rank, err := a.rankIn(ctx, auth, tenantId)
	if err != nil {
		return notFoundTenant(err, tenantId)
	}

	for _, role := range roles {
		if role == typepb.Role_ROLE_SUPER_ADMIN && !auth.IsAdmin() ||
			perms.Rank(role) > rank {

			return szerror.StatusForbiddenF("role %s can not be given", role)
		}
	}

	return nil
}

// TenantIds limits requested to the tenants where the caller may call the
// method; without requested, to all of them.
func (a *Authorizer) TenantIds(ctx context.Context, requested []string,
) (Scope, error) {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if auth.IsAdmin() {
		return Scope{Ids: requested}, nil
	}

	own, err := a.grantedTenants(ctx, auth)
	if err != nil {
		return Scope{}, err
	}

	return narrow(requested, own), nil
}

// grantedTenants returns the tenants where the caller may call the method.
func (a *Authorizer) grantedTenants(ctx context.Context,
	auth *headers.Auth) ([]string, error) {

	members, err := a.membersOf(ctx, auth)
	if err != nil {
		return nil, err
	}

	return tenantsOf(granted(methodOf(ctx), members)), nil
}

// noTenant is the scope of the rows of no tenant, the empty tenant id,
// which only the admin site sees.
func (a *Authorizer) noTenant(ctx context.Context) (Scope, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if !auth.IsAdmin() {
		return Scope{}, szerror.StatusForbiddenF(
			"the rows of no tenant need the admin site")
	}

	return Scope{Ids: []string{""}}, nil
}

// ResourceIds limits requested to the resources of the tenants where the
// caller may call the method; without requested, to all of them.
func (a *Authorizer) ResourceIds(ctx context.Context, requested []string,
) (Scope, error) {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if auth.IsAdmin() {
		return Scope{Ids: requested}, nil
	}

	tenantIds, err := a.grantedTenants(ctx, auth)
	if err != nil {
		return Scope{None: true}, err
	}

	if len(tenantIds) == 0 {
		return Scope{None: true}, nil
	}

	resp, err := a.resources.List(ctx,
		&platformpb.ListResourceRequest{TenantIds: tenantIds})
	if err != nil {
		return Scope{}, fmt.Errorf("resource.List: %w", err)
	}

	own := make([]string, 0, len(resp.GetResources()))
	for _, resource := range resp.GetResources() {
		own = append(own, resource.GetId())
	}

	return narrow(requested, own), nil
}

// CoMemberUserIds returns the ids of the users sharing a tenant with the
// caller, itself included.
func (a *Authorizer) CoMemberUserIds(ctx context.Context) ([]string, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	userId, err := userIdOf(auth)
	if err != nil {
		return nil, err
	}

	own, err := a.membersOf(ctx, auth)
	if err != nil || len(own) == 0 {
		return []string{userId}, err
	}

	resp, err := a.members.List(ctx,
		&platformpb.ListMemberRequest{TenantIds: tenantsOf(own)})
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	userIds := map[string]struct{}{userId: {}}
	for _, member := range resp.GetMembers() {
		userIds[member.GetUserId()] = struct{}{}
	}

	return slices.Collect(maps.Keys(userIds)), nil
}

// userIdOf returns the user of the token. Without it a member filter on
// the user would be dropped and match every member.
func userIdOf(auth *headers.Auth) (string, error) {
	if auth.GetUserId() == "" {
		return "", szerror.StatusUnauthorizedF("token has no user")
	}

	return auth.GetUserId(), nil
}

// narrow keeps the requested ids that are in allowed; without requested,
// all of allowed.
func narrow(requested, allowed []string) Scope {
	ids := allowed
	if len(requested) != 0 {
		own := make(map[string]struct{}, len(allowed))
		for _, id := range allowed {
			own[id] = struct{}{}
		}

		ids = make([]string, 0, len(requested))
		for _, id := range requested {
			if _, ok := own[id]; ok {
				ids = append(ids, id)
			}
		}
	}

	if len(ids) == 0 {
		return Scope{None: true}
	}

	return Scope{Ids: ids}
}

func notFoundTenant(err error, tenantId string) error {
	if errors.Is(err, errNotMember) {
		return szerror.StatusNotFoundF("tenant not found: id=%s", tenantId)
	}

	return err
}

func notFoundResource(id string) error {
	return szerror.StatusNotFoundF("resource not found: id=%s", id)
}
