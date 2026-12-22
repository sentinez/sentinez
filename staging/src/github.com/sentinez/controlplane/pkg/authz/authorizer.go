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

	"github.com/sentinez/controlplane/pkg/auditowner"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/pkg/szerror"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// The least role of a tenant for each kind of call.
const (
	// Read lets the caller see a tenant and what belongs to it.
	Read = typepb.Role_ROLE_MEMBER
	// Write lets the caller change the resources and the security rules.
	Write = typepb.Role_ROLE_LEADER
	// Manage lets the caller change the tenant and its members.
	Manage = typepb.Role_ROLE_ADMIN
	// Billing lets the caller change the plan of a tenant, which is what
	// the tenant pays for.
	Billing = typepb.Role_ROLE_SUPER_ADMIN
)

// Rank orders the roles: the higher, the more the role can do. An unknown
// role ranks 0.
func Rank(role typepb.Role) int {
	switch role {
	case typepb.Role_ROLE_SUPER_ADMIN:
		return 4
	case typepb.Role_ROLE_ADMIN:
		return 3
	case typepb.Role_ROLE_LEADER:
		return 2
	case typepb.Role_ROLE_MEMBER:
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
// The admin control plane may do anything. Any other caller acts through
// the roles of its memberships, read from the database on every call, so a
// change of role applies at once.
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

// RequireTenant fails unless the caller has at least role least in the
// tenant. A caller outside the tenant gets NotFound, so that it learns
// nothing of the tenant; one inside it without the role gets
// PermissionDenied.
func (a *Authorizer) RequireTenant(ctx context.Context, tenantId string,
	least typepb.Role) error {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	if _, err = a.rankIn(ctx, auth, tenantId, least); err != nil {
		return notFoundTenant(err, tenantId)
	}

	return nil
}

// RequireSuperAdmin fails unless the caller may write what belongs to no
// tenant, as the edge clusters: the admin control plane, or a user holding
// ROLE_SUPER_ADMIN in any tenant. Anyone else gets PermissionDenied.
func (a *Authorizer) RequireSuperAdmin(ctx context.Context) error {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	if auth.IsAdmin() {
		return nil
	}

	userId, err := userIdOf(auth)
	if err != nil {
		return err
	}

	resp, err := a.members.List(ctx,
		&platformpb.ListMemberRequest{UserId: userId})
	if err != nil {
		return fmt.Errorf("member.List: %w", err)
	}

	for _, member := range resp.GetMembers() {
		if RankOf(member.GetRoles()) >= Rank(Billing) {
			return nil
		}
	}

	return szerror.StatusForbiddenF("role %s is required", Billing)
}

// rankIn is RequireTenant that also returns the rank of the caller in the
// tenant; the admin control plane ranks above every role.
func (a *Authorizer) rankIn(ctx context.Context, auth *headers.Auth,
	tenantId string, least typepb.Role) (int, error) {

	auditowner.Set(ctx, tenantId, "")
	if auth.IsAdmin() {
		return Rank(typepb.Role_ROLE_SUPER_ADMIN), nil
	}

	userId, err := userIdOf(auth)
	if err != nil {
		return 0, err
	}

	rank, err := a.memberRank(ctx, tenantId, userId)
	if err != nil {
		return 0, err
	}

	if rank < Rank(least) {
		return 0, szerror.StatusForbiddenF(
			"role %s is required in tenant %s", least, tenantId)
	}

	return rank, nil
}

// memberRank returns the highest rank of the user in the tenant, or
// errNotMember.
func (a *Authorizer) memberRank(ctx context.Context, tenantId,
	userId string) (int, error) {

	resp, err := a.members.List(ctx, &platformpb.ListMemberRequest{
		TenantIds: []string{tenantId},
		UserId:    userId,
	})
	if err != nil {
		return 0, fmt.Errorf("member.List: %w", err)
	}

	if len(resp.GetMembers()) == 0 {
		return 0, errNotMember
	}

	rank := 0
	for _, member := range resp.GetMembers() {
		rank = max(rank, RankOf(member.GetRoles()))
	}

	return rank, nil
}

// RequireResource fails unless the caller has at least role least in the
// tenant of the resource, and returns the resource. A caller outside the
// tenant gets NotFound.
func (a *Authorizer) RequireResource(ctx context.Context, resourceId string,
	least typepb.Role) (*platformpb.Resource, error) {

	auditowner.Set(ctx, "", resourceId)
	resource, err := a.resources.Get(ctx, resourceId)
	if szerror.IsNotFound(err) {
		return nil, notFoundResource(resourceId)
	}
	if err != nil {
		return nil, fmt.Errorf("resource.Get: %w", err)
	}

	if err = a.RequireResourceOf(ctx, resource, least); err != nil {
		return nil, err
	}

	return resource, nil
}

// RequireResourceOf is RequireResource for a resource already read. The
// error of a caller outside the tenant does not name the tenant.
func (a *Authorizer) RequireResourceOf(ctx context.Context,
	resource *platformpb.Resource, least typepb.Role) error {

	auditowner.Set(ctx, "", resource.GetId())
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	_, err = a.rankIn(ctx, auth, resource.GetTenantId(), least)
	if errors.Is(err, errNotMember) {
		return notFoundResource(resource.GetId())
	}

	return err
}

// RequireOwner fails unless the caller has at least role least in the
// tenant of the resource of owner. The admin control plane passes even when
// the resource is gone.
func (a *Authorizer) RequireOwner(ctx context.Context, owner *typepb.Owner,
	least typepb.Role) error {

	auditowner.Set(ctx, owner.GetTenantId(), owner.GetResourceId())
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	if auth.IsAdmin() {
		return nil
	}

	_, err = a.RequireResource(ctx, owner.GetResourceId(), least)

	return err
}

// RequireGrant fails unless the caller may give roles to a member of the
// tenant: it must manage the tenant, and may not give a role above its own
// nor the super admin role, which only the admin control plane gives.
func (a *Authorizer) RequireGrant(ctx context.Context, tenantId string,
	roles []typepb.Role) error {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return err
	}

	rank, err := a.rankIn(ctx, auth, tenantId, Manage)
	if err != nil {
		return notFoundTenant(err, tenantId)
	}

	for _, role := range roles {
		if role == typepb.Role_ROLE_SUPER_ADMIN && !auth.IsAdmin() ||
			Rank(role) > rank {

			return szerror.StatusForbiddenF("role %s can not be given", role)
		}
	}

	return nil
}

// TenantIds limits requested to the tenants the caller is a member of;
// without requested, to all of them.
func (a *Authorizer) TenantIds(ctx context.Context, requested []string,
) (Scope, error) {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if auth.IsAdmin() {
		return Scope{Ids: requested}, nil
	}

	own, err := a.tenantIdsOf(ctx, auth)
	if err != nil {
		return Scope{}, err
	}

	return narrow(requested, own), nil
}

// noTenant is the scope of the rows of no tenant, the empty tenant id,
// which only the admin control plane sees.
func (a *Authorizer) noTenant(ctx context.Context) (Scope, error) {
	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if !auth.IsAdmin() {
		return Scope{}, szerror.StatusForbiddenF(
			"the rows of no tenant need the admin control plane")
	}

	return Scope{Ids: []string{""}}, nil
}

// ResourceIds limits requested to the resources of the tenants the caller
// is a member of; without requested, to all of them.
func (a *Authorizer) ResourceIds(ctx context.Context, requested []string,
) (Scope, error) {

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return Scope{}, err
	}

	if auth.IsAdmin() {
		return Scope{Ids: requested}, nil
	}

	tenantIds, err := a.tenantIdsOf(ctx, auth)
	if err != nil || len(tenantIds) == 0 {
		return Scope{None: true}, err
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

	tenantIds, err := a.tenantIdsOf(ctx, auth)
	if err != nil || len(tenantIds) == 0 {
		return []string{userId}, err
	}

	resp, err := a.members.List(ctx,
		&platformpb.ListMemberRequest{TenantIds: tenantIds})
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	userIds := map[string]struct{}{userId: {}}
	for _, member := range resp.GetMembers() {
		userIds[member.GetUserId()] = struct{}{}
	}

	return slices.Collect(maps.Keys(userIds)), nil
}

func (a *Authorizer) tenantIdsOf(ctx context.Context, auth *headers.Auth,
) ([]string, error) {
	userId, err := userIdOf(auth)
	if err != nil {
		return nil, err
	}

	resp, err := a.members.List(ctx,
		&platformpb.ListMemberRequest{UserId: userId})
	if err != nil {
		return nil, fmt.Errorf("member.List: %w", err)
	}

	tenantIds := make([]string, 0, len(resp.GetMembers()))
	for _, member := range resp.GetMembers() {
		tenantIds = append(tenantIds, member.GetTenantId())
	}

	return tenantIds, nil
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
