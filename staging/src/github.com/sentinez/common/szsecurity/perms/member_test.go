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
	"testing"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
)

const (
	_read      = typepb.Permission_PERMISSION_READ
	_write     = typepb.Permission_PERMISSION_WRITE
	_secRule   = typepb.Feature_FEATURE_SEC_RULE
	_event     = typepb.Feature_FEATURE_ANA_EVENT
	_leader    = typepb.Role_ROLE_LEADER
	_associate = typepb.Role_ROLE_ASSOCIATE
	_partner   = typepb.Role_ROLE_PARTNER
)

func roles(r ...typepb.Role) []typepb.Role { return r }

func access(f typepb.Feature, p ...typepb.Permission) *typepb.PartnerAccess {
	return &typepb.PartnerAccess{Grants: []*typepb.FeatureGrant{
		{Feature: f, Permissions: p},
	}}
}

// writeRule is a method the leaders and the partners of _secRule write by.
func writeRule() *typepb.XMethod {
	return &typepb.XMethod{Permission: _write, Feature: _secRule,
		Roles: roles(typepb.Role_ROLE_SUPER_ADMIN,
			typepb.Role_ROLE_ADMIN, _leader)}
}

func TestAllowMember_Allowed(t *testing.T) {
	tests := []struct {
		name       string
		giveMethod *typepb.XMethod
		giveRoles  []typepb.Role
		giveAccess *typepb.PartnerAccess
	}{
		{"no role needed", &typepb.XMethod{NoRole: true}, nil, nil},
		{"role listed", writeRule(), roles(_leader), nil},
		{"one of many", writeRule(), roles(_associate, _leader), nil},
		{"partner switched on", writeRule(), roles(_partner),
			access(_secRule, _read, _write)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NoError(t, AllowMember(
				tt.giveMethod, tt.giveRoles, tt.giveAccess))
		})
	}
}

func TestAllowMember_Denied(t *testing.T) {
	featureless := writeRule()
	featureless.Feature = 0

	tests := []struct {
		name       string
		giveMethod *typepb.XMethod
		giveRoles  []typepb.Role
		giveAccess *typepb.PartnerAccess
	}{
		{"nil method", nil, roles(_leader), nil},
		{"undeclared", &typepb.XMethod{}, roles(_leader), nil},
		{"no role", writeRule(), nil, nil},
		{"role not listed", writeRule(), roles(_associate), nil},
		{"partner by default", writeRule(), roles(_partner), nil},
		{"partner of another feature", writeRule(), roles(_partner),
			access(_event, _write)},
		{"partner that only reads", writeRule(), roles(_partner),
			access(_secRule, _read)},
		{"method without feature", featureless, roles(_partner),
			access(0, _write)},
		{"access without the partner role", writeRule(), roles(_associate),
			access(_secRule, _write)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Error(t, AllowMember(
				tt.giveMethod, tt.giveRoles, tt.giveAccess))
		})
	}
}

func TestRank(t *testing.T) {
	ordered := []typepb.Role{
		typepb.Role_ROLE_UNSPECIFIED,
		typepb.Role_ROLE_PARTNER,
		typepb.Role_ROLE_ASSOCIATE,
		typepb.Role_ROLE_MEMBER,
		typepb.Role_ROLE_LEADER,
		typepb.Role_ROLE_ADMIN,
		typepb.Role_ROLE_SUPER_ADMIN,
	}

	assert.Len(t, ordered, len(typepb.Role_name))
	for want, role := range ordered {
		assert.Equal(t, want, Rank(role), role)
	}
	assert.Equal(t, Rank(typepb.Role_ROLE_LEADER), RankOf([]typepb.Role{
		typepb.Role_ROLE_MEMBER, typepb.Role_ROLE_LEADER}))
}
