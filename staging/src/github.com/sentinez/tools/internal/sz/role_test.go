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
	"testing"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/compiler/protogen"
)

const (
	_read  = typepb.Permission_PERMISSION_READ
	_write = typepb.Permission_PERMISSION_WRITE
	_rule  = typepb.Feature_FEATURE_SEC_RULE
)

// _ranked the roles x_method.roles may hold, the highest first.
var _ranked = []typepb.Role{
	typepb.Role_ROLE_SUPER_ADMIN,
	typepb.Role_ROLE_ADMIN,
	typepb.Role_ROLE_LEADER,
	typepb.Role_ROLE_MEMBER,
	typepb.Role_ROLE_ASSOCIATE,
}

func planes(p ...typepb.Site) []typepb.Site { return p }

func TestRoleErrorValid(t *testing.T) {
	tests := []struct {
		name string
		give *typepb.XMethod
	}{
		{"public", &typepb.XMethod{Public: true}},
		{"admin plane only", &typepb.XMethod{Site: planes(
			typepb.Site_SITE_ADMIN)}},
		{"service only", &typepb.XMethod{Site: planes(
			typepb.Site_SITE_SERVICE)}},
		{"no role", &typepb.XMethod{NoRole: true}},
		{"every role reads", &typepb.XMethod{
			Permission: _read, Roles: _ranked, Feature: _rule}},
		{"any order, no feature", &typepb.XMethod{
			Permission: _write, Roles: []typepb.Role{
				typepb.Role_ROLE_ADMIN, typepb.Role_ROLE_SUPER_ADMIN}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NoError(t, roleError(tt.give))
		})
	}
}

func TestRoleErrorInvalid(t *testing.T) {
	top := _ranked[:1]
	tests := []struct {
		name string
		give *typepb.XMethod
		want error
	}{
		{"no option", nil, errRoleless},
		{"ignored plane", &typepb.XMethod{IgnoreSite: true},
			errRoleless},
		{"both", &typepb.XMethod{Permission: _read, Roles: top, NoRole: true},
			errRoleless},
		{"public with roles", &typepb.XMethod{Public: true, Roles: top},
			errUnreachable},
		{"feature without roles", &typepb.XMethod{
			NoRole: true, Feature: _rule}, errStray},
		{"no permission", &typepb.XMethod{Roles: top}, errNoPermission},
		{"partner", &typepb.XMethod{Permission: _read, Roles: []typepb.Role{
			typepb.Role_ROLE_SUPER_ADMIN, typepb.Role_ROLE_PARTNER}},
			errPartner},
		{"gap", &typepb.XMethod{Permission: _read, Roles: []typepb.Role{
			typepb.Role_ROLE_SUPER_ADMIN, typepb.Role_ROLE_LEADER}},
			errRoleGap},
		{"duplicate", &typepb.XMethod{Permission: _read, Roles: []typepb.Role{
			typepb.Role_ROLE_SUPER_ADMIN, typepb.Role_ROLE_SUPER_ADMIN}},
			errRoleGap},
		{"associate writes", &typepb.XMethod{
			Permission: _write, Roles: _ranked}, errAssociateWrites},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, roleError(tt.give), tt.want)
		})
	}
}

func TestCheckRolesNamesTheMethod(t *testing.T) {
	md := methodWith(t, &typepb.XMethod{}, false)
	file := &protogen.File{Services: []*protogen.Service{
		{Methods: []*protogen.Method{md}},
	}}

	assert.ErrorContains(t, CheckRoles(file), "test.S.M: ")
}
