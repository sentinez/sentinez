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
	// a member with it (KeepManager).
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
// A caller acts through its memberships: the x_method option of the called
// method (see [WithMethod]) says which roles, and which partners, may call
// it. They are read from the database on every call, so a change applies at
// once. A member of [SentinezTenantId] acts in every tenant as in its own.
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
// tenant, and errNotMember outside it.
func (a *Authorizer) rankIn(ctx context.Context, auth *headers.Auth,
	tenantId string) (int, error) {

	auditowner.Set(ctx, tenantId, "")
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
// the resource of owner. A super admin passes even when the resource is
// gone: what it owned stays.
func (a *Authorizer) RequireOwner(ctx context.Context,
	owner *typepb.Owner) error {

	auditowner.Set(ctx, owner.GetTenantId(), owner.GetResourceId())
	super, err := a.IsSuperAdmin(ctx)
	if err != nil || super {
		return err
	}

	_, err = a.RequireResource(ctx, owner.GetResourceId())

	return err
}

// RequireGrant fails unless the caller may give roles to a member of the
// tenant: it may call the method there, and may not give a role above its
// own. The members of SentinezTenantId act in every tenant: only a super
// admin changes them.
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

	if tenantId == SentinezTenantId && rank < perms.Rank(_superAdmin) {
		return szerror.StatusForbiddenF(
			"only a super admin changes the members of tenant %s", tenantId)
	}

	for _, role := range roles {
		if perms.Rank(role) > rank {
			return szerror.StatusForbiddenF("role %s can not be given", role)
		}
	}

	return nil
}

// KeepManager fails when member is the last that manages its tenant and would
// stop: with newRoles that rank lower, or with none (a removal). Nobody could
// manage the tenant any more.
func (a *Authorizer) KeepManager(ctx context.Context,
	member *platformpb.Member, newRoles []typepb.Role) error {

	tenantId := member.GetTenantId()
	least := managerOf(tenantId)
	manages := func(roles []typepb.Role) bool {
		return perms.RankOf(RolesIn(tenantId, roles)) >= perms.Rank(least)
	}

	if !manages(member.GetRoles()) || manages(newRoles) {
		return nil
	}

	members, err := a.listMembers(ctx,
		&platformpb.ListMemberRequest{TenantIds: []string{tenantId}})
	if err != nil {
		return err
	}

	if slices.ContainsFunc(members, func(other *platformpb.Member) bool {
		return other.GetId() != member.GetId() && manages(other.GetRoles())
	}) {
		return nil
	}

	return szerror.StatusForbiddenF(
		"tenant %s has to keep a member with role %s", tenantId, least)
}

// managerOf returns the least role that manages the members of the tenant.
func managerOf(tenantId string) typepb.Role {
	if tenantId == SentinezTenantId {
		return _superAdmin
	}

	return Manage
}

// TenantIds limits requested to the tenants where the caller may call the
// method; without requested, to all of them.
func (a *Authorizer) TenantIds(ctx context.Context, requested []string,
) (Scope, error) {

	tenantIds, all, err := a.grantedTenants(ctx)
	if err != nil {
		return Scope{}, err
	}

	if all {
		return Scope{Ids: requested}, nil
	}

	return narrow(requested, tenantIds), nil
}

// grantedTenants returns the tenants where the caller may call the method;
// all tells that it may in every one, and no id is then returned.
func (a *Authorizer) grantedTenants(ctx context.Context,
) (ids []string, all bool, err error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, false, err
	}

	members, err := a.membersOf(ctx, auth)
	if err != nil {
		return nil, false, err
	}

	members = granted(methodOf(ctx), members)
	if reachesAll(members) {
		return nil, true, nil
	}

	return tenantsOf(members), false, nil
}

// namedTenants is TenantIds that never leaves the scope open: a caller of
// every tenant names those it asks for.
func (a *Authorizer) namedTenants(ctx context.Context, requested []string,
) (Scope, error) {
	scope, err := a.TenantIds(ctx, requested)
	if err != nil || scope.None || len(scope.Ids) != 0 {
		return scope, err
	}

	return Scope{}, szerror.StatusInvalidArgumentF("tenant_ids is required")
}

// noTenant is the scope of the rows of no tenant, the empty tenant id,
// which only a super admin sees.
func (a *Authorizer) noTenant(ctx context.Context) (Scope, error) {
	super, err := a.IsSuperAdmin(ctx)
	if err != nil {
		return Scope{}, err
	}

	if !super {
		return Scope{}, szerror.StatusForbiddenF(
			"the rows of no tenant need a super admin")
	}

	return Scope{Ids: []string{""}}, nil
}

// ResourceIds limits requested to the resources of the tenants where the
// caller may call the method; without requested, to all of them.
func (a *Authorizer) ResourceIds(ctx context.Context, requested []string,
) (Scope, error) {

	tenantIds, all, err := a.grantedTenants(ctx)
	if err != nil {
		return Scope{}, err
	}

	if all {
		return Scope{Ids: requested}, nil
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

// UserIds limits requested, which names a user at least, to the users the
// caller sees: itself and the ones sharing a tenant with it, or any for a
// member of SentinezTenantId, unless it is a partner there.
func (a *Authorizer) UserIds(ctx context.Context, requested []string,
) (Scope, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	own, err := a.membersOf(ctx, auth)
	if err != nil {
		return Scope{}, err
	}

	people := slices.DeleteFunc(slices.Clone(own), isPartner)
	if reachesAll(people) {
		return Scope{Ids: requested}, nil
	}

	visible := []string{auth.GetUserId()}
	if len(own) != 0 {
		members, err := a.listMembers(ctx,
			&platformpb.ListMemberRequest{TenantIds: tenantsOf(own)})
		if err != nil {
			return Scope{}, err
		}

		for _, member := range members {
			visible = append(visible, member.GetUserId())
		}
	}

	return narrow(requested, visible), nil
}

func isPartner(member *platformpb.Member) bool {
	return slices.Contains(member.GetRoles(), typepb.Role_ROLE_PARTNER)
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
