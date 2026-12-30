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

package securitysvc

import (
	"context"
	"testing"

	"github.com/sentinez/common/szerror"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_userId     = "user_1"
	_tenantId   = "tnt_1"
	_resourceId = "rsrc_1" // of _tenantId
	_foreignId  = "rsrc_2" // of another tenant
	_ruleId     = "rule_1"
	_foreignRul = "rule_2"
)

// rows keeps the rows of a repository by id, and records what is written.
type rows[M interface{ GetId() string }] struct {
	byId    map[string]M
	created []M
	updated [][]string // the paths of each update
	deleted []string
}

func (r *rows[M]) Get(_ context.Context, id string) (M, error) {
	m, ok := r.byId[id]
	if !ok {
		return m, szerror.ErrNotFound
	}

	return m, nil
}

func (r *rows[M]) Create(_ context.Context, m M) (M, error) {
	r.created = append(r.created, m)
	return m, nil
}

func (r *rows[M]) Update(_ context.Context, _ M, paths []string) error {
	r.updated = append(r.updated, paths)
	return nil
}

func (r *rows[M]) Delete(_ context.Context, id string) error {
	r.deleted = append(r.deleted, id)
	return nil
}

// The repos embed the wrappers of import_test.go, one level deeper than
// rows, so that the methods of rows win.
type authSecRules struct {
	secRuleRepo
	*rows[*securitypb.SecRule]
	listed []*securitypb.ListSecRulesRequest
}

func (f *authSecRules) List(_ context.Context,
	req *securitypb.ListSecRulesRequest,
) ([]*securitypb.SecRule, int64, error) {
	f.listed = append(f.listed, req)
	return nil, 0, nil
}

type authRateLimits struct {
	secRateLimitRepo
	*rows[*securitypb.SecRateLimit]
}

type authRulesets struct {
	secRulesetRepo
	*rows[*securitypb.SecRuleset]
}

// fixture is a service whose caller, _userId, has role in _tenantId and no
// other tenant. The rules _ruleId belong to _resourceId, and _foreignRul
// to _foreignId.
type fixture struct {
	svc    *SecurityService
	rules  *authSecRules
	limits *authRateLimits
	crs    *authRulesets
	bots   *authBots
}

func ownedBy(resourceId string) *typepb.Owner {
	return &typepb.Owner{ResourceId: resourceId, TenantId: _tenantId}
}

// fixtureMembers is the member repo where _userId has role in _tenantId.
func fixtureMembers(
	t *testing.T, role typepb.Role) *membermock.MockIMember {
	t.Helper()

	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			// like the repo: a filter of tenants keeps only those
			inTenant := len(req.GetTenantIds()) == 0 ||
				req.GetTenantIds()[0] == _tenantId
			if req.GetUserId() != _userId || !inTenant {
				return &platformpb.ListMemberResponse{}, nil
			}

			return &platformpb.ListMemberResponse{
				Members: []*platformpb.Member{{
					UserId: _userId, TenantId: _tenantId,
					Roles: []typepb.Role{role},
				}},
			}, nil
		}).Maybe()

	return members
}

// fixtureResources is the resource repo of _resourceId, of _tenantId, and
// _foreignId, of another tenant.
func fixtureResources(t *testing.T) *resourcemock.MockIResource {
	t.Helper()

	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().Get(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, id string) (*platformpb.Resource, error) {
			switch id {
			case _resourceId:
				return &platformpb.Resource{Id: id, TenantId: _tenantId}, nil
			case _foreignId:
				return &platformpb.Resource{Id: id, TenantId: "tnt_2"}, nil
			default:
				return nil, szerror.ErrNotFound
			}
		}).Maybe()
	resources.EXPECT().List(mock.Anything, mock.Anything).Return(
		&platformpb.ListResourceResponse{
			Resources: []*platformpb.Resource{{Id: _resourceId}},
		}, nil).Maybe()

	return resources
}

func newFixture(t *testing.T, role typepb.Role) *fixture {
	t.Helper()

	members := fixtureMembers(t, role)
	resources := fixtureResources(t)

	f := &fixture{
		rules: &authSecRules{rows: &rows[*securitypb.SecRule]{
			byId: map[string]*securitypb.SecRule{
				_ruleId:     {Id: _ruleId, Owner: ownedBy(_resourceId)},
				_foreignRul: {Id: _foreignRul, Owner: ownedBy(_foreignId)},
			}}},
		limits: &authRateLimits{rows: &rows[*securitypb.SecRateLimit]{
			byId: map[string]*securitypb.SecRateLimit{
				_ruleId:     {Id: _ruleId, Owner: ownedBy(_resourceId)},
				_foreignRul: {Id: _foreignRul, Owner: ownedBy(_foreignId)},
			}}},
		crs: &authRulesets{rows: &rows[*securitypb.SecRuleset]{
			byId: map[string]*securitypb.SecRuleset{
				_ruleId:     {Id: _ruleId, Owner: ownedBy(_resourceId)},
				_foreignRul: {Id: _foreignRul, Owner: ownedBy(_foreignId)},
			}}},
	}
	f.bots = newAuthBots()
	f.svc = New(nil, f.rules, f.limits, f.crs, f.bots,
		authz.New(members, resources))

	return f
}

func portalUser(t *testing.T) context.Context {
	t.Helper()

	return headerstest.User(t.Context(), _userId)
}

func adminUser(t *testing.T) context.Context {
	t.Helper()

	return headerstest.Admin(t.Context())
}

func secRuleOf(resourceId string) *securitypb.SecRule {
	return &securitypb.SecRule{Owner: &typepb.Owner{
		ResourceId: resourceId, TenantId: "tnt_evil",
	}}
}

const (
	_associate = typepb.Role_ROLE_ASSOCIATE
	_member    = typepb.Role_ROLE_MEMBER
	_leader    = typepb.Role_ROLE_LEADER
)

var _secRuleAccess = []struct {
	name     string
	giveRole typepb.Role
	call     func(*SecurityService, context.Context) error
	wantCode codes.Code
}{
	{"associate reads", _associate, func(s *SecurityService, c context.Context,
	) error {
		_, err := s.GetSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceGetSecRule()),
			&securitypb.GetSecRuleRequest{Id: _ruleId})
		return err
	}, codes.OK},
	{"associate can not create", _associate, func(s *SecurityService,
		c context.Context) error {
		_, err := s.CreateSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceCreateSecRule()),
			&securitypb.CreateSecRuleRequest{
				Secrule: secRuleOf(_resourceId)})
		return err
	}, codes.PermissionDenied},
	{"associate can not update", _associate, func(s *SecurityService,
		c context.Context) error {
		_, err := s.UpdateSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceUpdateSecRule()),
			&securitypb.UpdateSecRuleRequest{
				Id: _ruleId, Secrule: &securitypb.SecRule{}})
		return err
	}, codes.PermissionDenied},
	{"associate can not delete", _associate, func(s *SecurityService,
		c context.Context) error {
		_, err := s.DeleteSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceDeleteSecRule()),
			&securitypb.DeleteSecRuleRequest{Id: _ruleId})
		return err
	}, codes.PermissionDenied},
	{"member creates", _member, func(s *SecurityService,
		c context.Context) error {
		_, err := s.CreateSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceCreateSecRule()),
			&securitypb.CreateSecRuleRequest{
				Secrule: secRuleOf(_resourceId)})
		return err
	}, codes.OK},
	{"member deletes", _member, func(s *SecurityService,
		c context.Context) error {
		_, err := s.DeleteSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceDeleteSecRule()),
			&securitypb.DeleteSecRuleRequest{Id: _ruleId})
		return err
	}, codes.OK},
	{"create on a foreign resource", _leader, func(s *SecurityService,
		c context.Context) error {
		_, err := s.CreateSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceCreateSecRule()),
			&securitypb.CreateSecRuleRequest{
				Secrule: secRuleOf(_foreignId)})
		return err
	}, codes.NotFound},
	{"get a foreign rule", _leader, func(s *SecurityService,
		c context.Context) error {
		_, err := s.GetSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceGetSecRule()),
			&securitypb.GetSecRuleRequest{Id: _foreignRul})
		return err
	}, codes.NotFound},
	{"delete a foreign rule", _leader, func(s *SecurityService,
		c context.Context) error {
		_, err := s.DeleteSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceDeleteSecRule()),
			&securitypb.DeleteSecRuleRequest{Id: _foreignRul})
		return err
	}, codes.NotFound},
	{"update a missing rule", _leader, func(s *SecurityService,
		c context.Context) error {
		_, err := s.UpdateSecRule(
			authz.WithMethod(c, securitypb.GetSecurityServiceUpdateSecRule()),
			&securitypb.UpdateSecRuleRequest{
				Id: "rule_x", Secrule: &securitypb.SecRule{}})
		return err
	}, codes.NotFound},
}

func TestSecRuleAccess(t *testing.T) {
	for _, tt := range _secRuleAccess {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.giveRole)

			err := tt.call(f.svc, portalUser(t))

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestCreateSecRuleTakesTheTenantOfTheResource(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_LEADER)

	_, err := f.svc.CreateSecRule(
		authz.WithMethod(portalUser(t),
			securitypb.GetSecurityServiceCreateSecRule()),
		&securitypb.CreateSecRuleRequest{Secrule: secRuleOf(_resourceId)})

	require.NoError(t, err)
	require.Len(t, f.rules.created, 1)
	assert.Equal(t, _tenantId, f.rules.created[0].GetOwner().GetTenantId())
}

func TestAdminControlPlaneTouchesAnyRule(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.DeleteSecRule(adminUser(t),
		&securitypb.DeleteSecRuleRequest{Id: _foreignRul})

	require.NoError(t, err)
	assert.Equal(t, []string{_foreignRul}, f.rules.deleted)
}

func TestListSecRulesIsScoped(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.ListSecRules(
		authz.WithMethod(portalUser(t),
			securitypb.GetSecurityServiceListSecRules()),
		&securitypb.ListSecRulesRequest{
			ResourceIds: []string{_resourceId, _foreignId},
		})

	require.NoError(t, err)
	require.Len(t, f.rules.listed, 1)
	assert.Equal(t, []string{_resourceId}, f.rules.listed[0].GetResourceIds())
}

func TestListSecRulesOfOthersRunsNoQuery(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.ListSecRules(
		authz.WithMethod(portalUser(t),
			securitypb.GetSecurityServiceListSecRules()),
		&securitypb.ListSecRulesRequest{
			ResourceIds: []string{_foreignId},
		})

	require.NoError(t, err)
	assert.Empty(t, f.rules.listed, "an empty filter would list every rule")
}

func TestListSecRulesWithoutFilterIsScoped(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.ListSecRules(
		authz.WithMethod(portalUser(t),
			securitypb.GetSecurityServiceListSecRules()),
		&securitypb.ListSecRulesRequest{})

	require.NoError(t, err)
	require.Len(t, f.rules.listed, 1)
	assert.Equal(t, []string{_resourceId}, f.rules.listed[0].GetResourceIds())
}

func TestListSecRulesAsAdminIsNotScoped(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.ListSecRules(adminUser(t),
		&securitypb.ListSecRulesRequest{})

	require.NoError(t, err)
	require.Len(t, f.rules.listed, 1)
	assert.Empty(t, f.rules.listed[0].GetResourceIds())
}

func validLimit(resourceId string) *securitypb.SecRateLimit {
	return &securitypb.SecRateLimit{
		TimeWindow: "10s", MaxRequests: 5, Owner: ownedBy(resourceId),
	}
}

func validCrs(resourceId string) *securitypb.SecRuleset {
	return &securitypb.SecRuleset{
		Setting: &secpb.Setting{}, Owner: ownedBy(resourceId),
	}
}

var _limitAndCrsAccess = []struct {
	name     string
	giveRole typepb.Role
	call     func(*SecurityService, context.Context) error
	wantCode codes.Code
}{
	{"get a foreign rate limit", typepb.Role_ROLE_ADMIN,
		func(s *SecurityService, c context.Context) error {
			_, err := s.GetSecRateLimit(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceGetSecRateLimit()),
				&securitypb.GetSecRateLimitRequest{Id: _foreignRul})
			return err
		}, codes.NotFound},
	{"delete a foreign rate limit", typepb.Role_ROLE_ADMIN,
		func(s *SecurityService, c context.Context) error {
			_, err := s.DeleteSecRateLimit(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceDeleteSecRateLimit()),
				&securitypb.DeleteSecRateLimitRequest{Id: _foreignRul})
			return err
		}, codes.NotFound},
	{"associate can not create a rate limit", _associate,
		func(s *SecurityService, c context.Context) error {
			_, err := s.CreateSecRateLimit(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceCreateSecRateLimit()),
				&securitypb.CreateSecRateLimitRequest{
					Secratelimit: validLimit(_resourceId)})
			return err
		}, codes.PermissionDenied},
	{"create a rate limit on a foreign resource", typepb.Role_ROLE_ADMIN,
		func(s *SecurityService, c context.Context) error {
			_, err := s.CreateSecRateLimit(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceCreateSecRateLimit()),
				&securitypb.CreateSecRateLimitRequest{
					Secratelimit: validLimit(_foreignId)})
			return err
		}, codes.NotFound},
	{"get a foreign ruleset", typepb.Role_ROLE_ADMIN,
		func(s *SecurityService, c context.Context) error {
			_, err := s.GetSecRuleset(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceGetSecRuleset()),
				&securitypb.GetSecRulesetRequest{Id: _foreignRul})
			return err
		}, codes.NotFound},
	{"associate can not delete a ruleset", _associate,
		func(s *SecurityService, c context.Context) error {
			_, err := s.DeleteSecRuleset(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceDeleteSecRuleset()),
				&securitypb.DeleteSecRulesetRequest{Id: _ruleId})
			return err
		}, codes.PermissionDenied},
	{"create a ruleset on a foreign resource", typepb.Role_ROLE_ADMIN,
		func(s *SecurityService, c context.Context) error {
			_, err := s.CreateSecRuleset(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceCreateSecRuleset()),
				&securitypb.CreateSecRulesetRequest{
					Secruleset: validCrs(_foreignId)})
			return err
		}, codes.NotFound},
	{"leader creates a ruleset", typepb.Role_ROLE_LEADER,
		func(s *SecurityService, c context.Context) error {
			_, err := s.CreateSecRuleset(
				authz.WithMethod(c,
					securitypb.GetSecurityServiceCreateSecRuleset()),
				&securitypb.CreateSecRulesetRequest{
					Secruleset: validCrs(_resourceId)})
			return err
		}, codes.OK},
}

func TestRateLimitAndRulesetAccess(t *testing.T) {
	for _, tt := range _limitAndCrsAccess {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.giveRole)

			err := tt.call(f.svc, portalUser(t))

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}
