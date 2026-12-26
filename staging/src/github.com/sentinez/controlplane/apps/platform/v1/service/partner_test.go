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
	"testing"

	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	"github.com/sentinez/controlplane/pkg/auditchange"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_partnerRole = typepb.Role_ROLE_PARTNER
	_auditLog    = typepb.Feature_FEATURE_ANA_AUDIT_LOG
	_secRule     = typepb.Feature_FEATURE_SEC_RULE
	_readPerm    = typepb.Permission_PERMISSION_READ
	_writePerm   = typepb.Permission_PERMISSION_WRITE
)

func grant(f typepb.Feature, p ...typepb.Permission) *typepb.FeatureGrant {
	return &typepb.FeatureGrant{Feature: f, Permissions: p}
}

func accessOf(grants ...*typepb.FeatureGrant) *typepb.PartnerAccess {
	return &typepb.PartnerAccess{Grants: grants}
}

func TestCheckPartner(t *testing.T) {
	partner := roleOf(_partnerRole)
	tests := []struct {
		name       string
		giveRoles  []typepb.Role
		giveAccess *typepb.PartnerAccess
		wantCode   codes.Code
	}{
		{"no access", partner, nil, codes.OK},
		{"read and write", partner,
			accessOf(grant(_secRule, _readPerm, _writePerm)), codes.OK},
		{"another role", roleOf(typepb.Role_ROLE_ADMIN), nil, codes.OK},
		{"two roles", []typepb.Role{_partnerRole, typepb.Role_ROLE_MEMBER},
			nil, codes.InvalidArgument},
		{"access of another role", roleOf(typepb.Role_ROLE_ADMIN),
			accessOf(), codes.InvalidArgument},
		{"nothing to write", partner,
			accessOf(grant(_auditLog, _writePerm)), codes.InvalidArgument},
		{"a feature twice", partner, accessOf(grant(_secRule, _readPerm),
			grant(_secRule, _writePerm)), codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkPartner(tt.giveRoles, tt.giveAccess)

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

// updatePartner updates _memberId, a partner that may read the security
// rules, to role and access, and expects the repo and the audit log to get
// want.
func updatePartner(t *testing.T, role typepb.Role,
	access, want *typepb.PartnerAccess) {
	t.Helper()

	repo := membermock.NewMockIMember(t)
	repo.EXPECT().Get(mock.Anything, _memberId).Return(
		&platformpb.Member{Id: _memberId, Roles: roleOf(_partnerRole),
			PartnerAccess: accessOf(grant(_secRule, _readPerm))}, nil)
	stored := &platformpb.Member{
		Id: _memberId, Roles: roleOf(role), PartnerAccess: want}
	repo.EXPECT().Update(mock.Anything, stored).Return(nil)
	ctx, change := auditchange.With(asAdmin(t))

	_, err := New(nil, nil, repo, nil, nil).UpdateMember(ctx,
		&platformpb.UpdateMemberRequest{
			Id: _memberId, Roles: roleOf(role), PartnerAccess: access})

	require.NoError(t, err)
	_, after, paths := change.Get()
	assert.Equal(t, stored, after)
	assert.Equal(t, []string{
		platformpb.Member_Roles, platformpb.Member_PartnerAccess}, paths)
}

func TestUpdateMemberPartnerAccess(t *testing.T) {
	had, asked := accessOf(grant(_secRule, _readPerm)),
		accessOf(grant(_auditLog, _readPerm))
	tests := []struct {
		name       string
		giveRole   typepb.Role
		giveAccess *typepb.PartnerAccess
		want       *typepb.PartnerAccess
	}{
		{"replaced", _partnerRole, asked, asked},
		{"switched off", _partnerRole, accessOf(), accessOf()},
		{"kept when unset", _partnerRole, nil, had},
		{"dropped with the role", typepb.Role_ROLE_MEMBER, nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updatePartner(t, tt.giveRole, tt.giveAccess, tt.want)
		})
	}
}
