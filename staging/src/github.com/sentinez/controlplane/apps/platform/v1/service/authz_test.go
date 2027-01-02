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
	"context"
	"slices"
	"testing"

	"github.com/sentinez/common/szerror"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	tenantmock "github.com/sentinez/controlplane/apps/platform/v1/repos/tenants/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_otherTenantId = "tnt_other"
	_resourceId    = "rsrc_1"
)

func roleOf(role typepb.Role) []typepb.Role { return []typepb.Role{role} }

// memberships makes the member repo answer the lookups of userId: it is a
// member of _tenantId with role, and of no other tenant.
func memberships(t *testing.T, userId string, role typepb.Role,
) *membermock.MockIMember {
	t.Helper()

	return membershipIn(t, _tenantId, userId, role)
}

// membershipIn is memberships in the tenant in.
func membershipIn(t *testing.T, in, userId string, role typepb.Role,
) *membermock.MockIMember {
	t.Helper()

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			asked := len(req.GetTenantIds()) == 0 ||
				slices.Contains(req.GetTenantIds(), in)
			if !asked || req.GetUserId() != userId {
				return &platformpb.ListMemberResponse{}, nil
			}

			return &platformpb.ListMemberResponse{
				Members: []*platformpb.Member{{
					Id: "mem_self", UserId: userId, TenantId: in,
					Roles: roleOf(role),
				}},
			}, nil
		}).Maybe()

	return repo
}

var _tenantCallCases = []struct {
	name       string
	giveRole   typepb.Role
	giveTenant string
	call       func(*Service, context.Context, string) error
	wantCode   codes.Code
}{
	{"get a tenant of others", typepb.Role_ROLE_ADMIN, _otherTenantId,
		func(s *Service, c context.Context, id string) error {
			_, err := s.GetTenant(
				authz.WithMethod(c, platformpb.GetPlatformServiceGetTenant()),
				&platformpb.GetTenantRequest{Id: id})
			return err
		}, codes.NotFound},
	{"a leader can not update", typepb.Role_ROLE_LEADER, _tenantId,
		func(s *Service, c context.Context, id string) error {
			_, err := s.UpdateTenant(
				authz.WithMethod(c,
					platformpb.GetPlatformServiceUpdateTenant()),
				&platformpb.UpdateTenantRequest{Id: id})
			return err
		}, codes.PermissionDenied},
	{"a member can not delete", typepb.Role_ROLE_MEMBER, _tenantId,
		func(s *Service, c context.Context, id string) error {
			_, err := s.DeleteTenant(
				authz.WithMethod(c,
					platformpb.GetPlatformServiceDeleteTenant()),
				&platformpb.DeleteTenantRequest{Id: id})
			return err
		}, codes.PermissionDenied},
}

func TestTenantCallsNeedARole(t *testing.T) {
	for _, tt := range _tenantCallCases {
		t.Run(tt.name, func(t *testing.T) {
			tenants := tenantmock.NewMockITenant(t)
			tenants.EXPECT().Get(mock.Anything, mock.Anything).
				Return(&platformpb.Tenant{Id: _tenantId}, nil).Maybe()
			members := memberships(t, "user_1", tt.giveRole)
			svc := New(nil, nil, members, tenants, nil)

			err := tt.call(svc, asUser(t, "user_1"), tt.giveTenant)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestListTenantIsScoped(t *testing.T) {
	tenants := tenantmock.NewMockITenant(t)
	tenants.EXPECT().List(mock.Anything, mock.MatchedBy(
		func(req *platformpb.ListTenantRequest) bool {
			return len(req.GetIds()) == 1 && req.GetIds()[0] == _tenantId
		})).Return(&platformpb.ListTenantResponse{}, nil)

	svc := New(nil, nil,
		memberships(t, "user_1", typepb.Role_ROLE_MEMBER), tenants, nil)

	_, err := svc.ListTenant(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceListTenant()),
		&platformpb.ListTenantRequest{})

	require.NoError(t, err)
}

func TestListTenantWithoutMembership(t *testing.T) {
	svc := New(nil, nil, memberships(t, "user_1", typepb.Role_ROLE_ADMIN),
		tenantmock.NewMockITenant(t), nil) // List must not run: no filter = all

	resp, err := svc.ListTenant(
		authz.WithMethod(asUser(t, "user_9"),
			platformpb.GetPlatformServiceListTenant()),
		&platformpb.ListTenantRequest{})

	require.NoError(t, err)
	assert.Empty(t, resp.GetTenants())
}

func TestListMemberIsScoped(t *testing.T) {
	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.MatchedBy(
		func(req *platformpb.ListMemberRequest) bool {
			return req.GetUserId() == "user_1"
		})).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			if len(req.GetTenantIds()) == 0 {
				return &platformpb.ListMemberResponse{}, nil // own lookup
			}
			assert.Equal(t, []string{_tenantId}, req.GetTenantIds())

			return &platformpb.ListMemberResponse{}, nil
		})

	_, err := New(nil, nil, members, nil, nil).ListMember(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceListMember()),
		&platformpb.ListMemberRequest{UserId: "user_1"})

	require.NoError(t, err)
}

func TestCreateMemberTable(t *testing.T) {
	tests := []struct {
		name       string
		giveRole   typepb.Role
		giveTenant string
		giveGrant  typepb.Role
		wantCode   codes.Code
	}{
		{"leader can not add", typepb.Role_ROLE_LEADER, _tenantId,
			typepb.Role_ROLE_MEMBER, codes.PermissionDenied},
		{"admin of another tenant", typepb.Role_ROLE_ADMIN, _otherTenantId,
			typepb.Role_ROLE_MEMBER, codes.NotFound},
		{"admin can not give super admin", typepb.Role_ROLE_ADMIN, _tenantId,
			typepb.Role_ROLE_SUPER_ADMIN, codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			members := memberships(t, "user_1", tt.giveRole)
			svc := New(nil, nil, members, nil, nil)

			_, err := svc.CreateMember(
				authz.WithMethod(asUser(t, "user_1"),
					platformpb.GetPlatformServiceCreateMember()),
				&platformpb.CreateMemberRequest{
					UserId: "user_2", TenantId: tt.giveTenant,
					Roles: roleOf(tt.giveGrant),
				})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// memberOf is a member the repo returns for Get, in a tenant with the
// given other members.
func memberOf(t *testing.T, target *platformpb.Member,
	others ...*platformpb.Member,
) *membermock.MockIMember {
	t.Helper()

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, target.GetId()).Return(target, nil).Maybe()
	repo.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			all := append([]*platformpb.Member{target}, others...)
			var found []*platformpb.Member
			for _, m := range all {
				if req.GetUserId() == "" || req.GetUserId() == m.GetUserId() {
					found = append(found, m)
				}
			}

			return &platformpb.ListMemberResponse{Members: found}, nil
		}).Maybe()
	repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Maybe()
	repo.EXPECT().Delete(mock.Anything, mock.Anything).Return(nil).Maybe()

	return repo
}

func adminMember(id, userId string) *platformpb.Member {
	return &platformpb.Member{
		Id: id, UserId: userId, TenantId: _tenantId,
		Roles: roleOf(typepb.Role_ROLE_ADMIN),
	}
}

func TestDeleteLastAdmin(t *testing.T) {
	self := adminMember("mem_1", "user_1")

	_, err := New(nil, nil, memberOf(t, self), nil, nil).
		DeleteMember(
			authz.WithMethod(asUser(t, "user_1"),
				platformpb.GetPlatformServiceDeleteMember()),
			&platformpb.DeleteMemberRequest{
				Id: "mem_1",
			})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestDeleteAdminWithAnotherLeft(t *testing.T) {
	self := adminMember("mem_1", "user_1")
	other := adminMember("mem_2", "user_2")

	_, err := New(nil, nil, memberOf(t, other, self), nil, nil).
		DeleteMember(
			authz.WithMethod(asUser(t, "user_1"),
				platformpb.GetPlatformServiceDeleteMember()),
			&platformpb.DeleteMemberRequest{
				Id: "mem_2",
			})

	require.NoError(t, err)
}

func TestDemoteLastAdmin(t *testing.T) {
	self := adminMember("mem_1", "user_1")

	_, err := New(nil, nil, memberOf(t, self), nil, nil).
		UpdateMember(
			authz.WithMethod(asUser(t, "user_1"),
				platformpb.GetPlatformServiceUpdateMember()),
			&platformpb.UpdateMemberRequest{
				Id: "mem_1", Roles: roleOf(typepb.Role_ROLE_MEMBER),
			})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestUpdateMemberWithoutRolesKeepsLastAdmin(t *testing.T) {
	self := adminMember("mem_1", "user_1")

	_, err := New(nil, nil, memberOf(t, self), nil, nil).
		UpdateMember(
			authz.WithMethod(asUser(t, "user_1"),
				platformpb.GetPlatformServiceUpdateMember()),
			&platformpb.UpdateMemberRequest{
				Id: "mem_1",
			})

	require.NoError(t, err)
}

func TestAdminCanNotTouchSuperAdmin(t *testing.T) {
	super := &platformpb.Member{
		Id: "mem_2", UserId: "user_2", TenantId: _tenantId,
		Roles: roleOf(typepb.Role_ROLE_SUPER_ADMIN),
	}
	self := adminMember("mem_1", "user_1")

	_, err := New(nil, nil, memberOf(t, super, self), nil, nil).
		DeleteMember(
			authz.WithMethod(asUser(t, "user_1"),
				platformpb.GetPlatformServiceDeleteMember()),
			&platformpb.DeleteMemberRequest{
				Id: "mem_2",
			})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

var _resourceRoleCases = []struct {
	name     string
	giveRole typepb.Role
	call     func(*Service, context.Context) error
	wantCode codes.Code
}{
	{"member can not update", typepb.Role_ROLE_MEMBER,
		func(s *Service, ctx context.Context) error {
			_, err := s.UpdateResource(ctx,
				&platformpb.UpdateResourceRequest{Id: _resourceId})
			return err
		}, codes.PermissionDenied},
	{"member can not delete", typepb.Role_ROLE_MEMBER,
		func(s *Service, ctx context.Context) error {
			_, err := s.DeleteResource(ctx,
				&platformpb.DeleteResourceRequest{Id: _resourceId})
			return err
		}, codes.PermissionDenied},
	{"member can not create", typepb.Role_ROLE_MEMBER,
		func(s *Service, ctx context.Context) error {
			_, err := s.CreateResource(ctx,
				&platformpb.CreateResourceRequest{TenantId: _tenantId})
			return err
		}, codes.PermissionDenied},
}

func TestResourceNeedsRole(t *testing.T) {
	for _, tt := range _resourceRoleCases {
		t.Run(tt.name, func(t *testing.T) {
			resources := resourcemock.NewMockIResource(t)
			resources.EXPECT().Get(mock.Anything, _resourceId).
				Return(&platformpb.Resource{
					Id: _resourceId, TenantId: _tenantId,
				}, nil).Maybe()
			svc := New(nil, resources, memberships(t, "user_1", tt.giveRole),
				nil, nil)

			err := tt.call(svc, asUser(t, "user_1"))

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestResourceOfOthersIsNotFound(t *testing.T) {
	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().Get(mock.Anything, _resourceId).Return(
		&platformpb.Resource{Id: _resourceId, TenantId: _otherTenantId}, nil)
	svc := New(nil, resources,
		memberships(t, "user_1", typepb.Role_ROLE_ADMIN), nil, nil)

	_, err := svc.GetResource(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceGetResource()),
		&platformpb.GetResourceRequest{Id: _resourceId})

	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.NotContains(t, err.Error(), _otherTenantId)
}

func TestResourceMissingIsNotFound(t *testing.T) {
	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().Get(mock.Anything, _resourceId).
		Return(nil, szerror.ErrNotFound)
	svc := New(nil, resources,
		memberships(t, "user_1", typepb.Role_ROLE_ADMIN), nil, nil)

	_, err := svc.DeleteResource(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceDeleteResource()),
		&platformpb.DeleteResourceRequest{Id: _resourceId})

	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestListResourceIsScoped(t *testing.T) {
	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().List(mock.Anything, mock.MatchedBy(
		func(req *platformpb.ListResourceRequest) bool {
			return len(req.GetTenantIds()) == 1 &&
				req.GetTenantIds()[0] == _tenantId
		})).Return(&platformpb.ListResourceResponse{}, nil)
	svc := New(nil, resources,
		memberships(t, "user_1", typepb.Role_ROLE_MEMBER), nil, nil)

	_, err := svc.ListResource(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceListResource()),
		&platformpb.ListResourceRequest{})

	require.NoError(t, err)
}

func TestListResourceOfOthers(t *testing.T) {
	svc := New(nil, resourcemock.NewMockIResource(t),
		memberships(t, "user_1", typepb.Role_ROLE_MEMBER), nil, nil)

	resp, err := svc.ListResource(
		authz.WithMethod(asUser(t, "user_1"),
			platformpb.GetPlatformServiceListResource()),
		&platformpb.ListResourceRequest{TenantIds: []string{_otherTenantId}})

	require.NoError(t, err)
	assert.Empty(t, resp.GetResources())
}

// tenantOnPlan is a repo whose tenant _tenantId is on plan; it expects an
// update only when wantUpdate.
func tenantOnPlan(t *testing.T, plan typepb.Plan, wantUpdate bool,
) *tenantmock.MockITenant {
	t.Helper()

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Get(mock.Anything, _tenantId).
		Return(&platformpb.Tenant{Id: _tenantId, Plan: plan}, nil)

	if wantUpdate {
		repo.EXPECT().Update(mock.Anything, mock.Anything, mock.Anything).
			Return(nil)
	}

	return repo
}

// What the cases of TestUpdateTenantPlan give.
const (
	_free     = typepb.Plan_PLAN_FREE
	_std      = typepb.Plan_PLAN_STANDARD
	_pro      = typepb.Plan_PLAN_PRO
	_admin    = typepb.Role_ROLE_ADMIN
	_super    = typepb.Role_ROLE_SUPER_ADMIN
	_sentinez = authz.SentinezTenantId
)

var _planCases = []struct {
	name        string
	giveIn      string
	giveRole    typepb.Role
	giveCurrent typepb.Plan
	givePlan    typepb.Plan
	wantCode    codes.Code
}{
	{"admin picks a higher plan", _tenantId, _admin, _free, _pro,
		codes.PermissionDenied},
	{"admin picks a lower plan", _tenantId, _admin, _pro, _std,
		codes.PermissionDenied},
	{"admin keeps the plan", _tenantId, _admin, _std, _std, codes.OK},
	{"admin leaves the plan out", _tenantId, _admin, _std,
		typepb.Plan_PLAN_UNSPECIFIED, codes.OK},
	{"super admin", _sentinez, _super, _free, _pro, codes.OK},
	{"admin of sentinez", _sentinez, _admin, _free, _pro,
		codes.PermissionDenied},
	{"super admin of no sentinez", _tenantId, _super, _free, _pro,
		codes.PermissionDenied},
}

func TestUpdateTenantPlan(t *testing.T) {
	for _, tt := range _planCases {
		t.Run(tt.name, func(t *testing.T) {
			svc := New(nil, nil,
				membershipIn(t, tt.giveIn, "user_1", tt.giveRole),
				tenantOnPlan(t, tt.giveCurrent, tt.wantCode == codes.OK), nil)

			_, err := svc.UpdateTenant(
				authz.WithMethod(asUser(t, "user_1"),
					platformpb.GetPlatformServiceUpdateTenant()),
				&platformpb.UpdateTenantRequest{Id: _tenantId,
					Tenant: &platformpb.Tenant{
						Name: "acme", Plan: tt.givePlan}})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestUpdateTenantPlanAsAdminSite(t *testing.T) {
	svc := New(nil, nil, nil, tenantOnPlan(t, typepb.Plan_PLAN_FREE, true), nil)

	_, err := svc.UpdateTenant(asAdmin(t), &platformpb.UpdateTenantRequest{
		Id:     _tenantId,
		Tenant: &platformpb.Tenant{Plan: typepb.Plan_PLAN_PRO},
	})

	require.NoError(t, err)
}

func TestNewTenantPlan(t *testing.T) {
	const (
		unset = typepb.Plan_PLAN_UNSPECIFIED
		free  = typepb.Plan_PLAN_FREE
		pro   = typepb.Plan_PLAN_PRO

		portal = typepb.Site_SITE_PORTAL
		admin  = typepb.Site_SITE_ADMIN
	)

	tests := []struct {
		name     string
		giveSite typepb.Site
		givePlan typepb.Plan
		wantPlan typepb.Plan
		wantCode codes.Code
	}{
		{"portal, none given", portal, unset, free, codes.OK},
		{"portal, free", portal, free, free, codes.OK},
		{"portal, a paid plan", portal, pro, unset, codes.PermissionDenied},
		{"admin site, a paid plan", admin, pro, pro, codes.OK},
		{"admin site, none given", admin, unset, free, codes.OK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := &headers.Auth{Context: &typepb.Context{
				Site: tt.giveSite,
			}}

			got, err := newTenantPlan(auth, tt.givePlan)

			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, tt.wantPlan, got)
		})
	}
}
