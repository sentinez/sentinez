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

package memberrepo

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

var _ platformrepos.IMember = (*Members)(nil)

func New(ctx context.Context,
	p dbx.Platform) (platformrepos.IMember, error) {
	storage, err := sqlb.Open[platformpb.Member](ctx, p,
		schema.PlatformMembers())
	if err != nil {
		return nil, err
	}

	return &Members{
		storage: storage,
	}, nil
}

// The partner_access column holds the proto JSON of the access, the enums
// by their number: renaming a feature does not lose what was granted.
var _marshalAccess = protojson.MarshalOptions{
	UseProtoNames: true, UseEnumNumbers: true,
}

type Members struct {
	storage dbx.Database[platformpb.Member]
}

// listConditions maps the filters of the request to WHERE conditions,
// all of them must match.
func listConditions(req *platformpb.ListMemberRequest) []sqlb.Sqlizer {
	var conds []sqlb.Sqlizer

	// a slice becomes tenant_id IN (...)
	if tenantIds := req.GetTenantIds(); len(tenantIds) != 0 {
		conds = append(conds, sqlb.Eq{platformpb.Member_TenantId: tenantIds})
	}

	if userId := req.GetUserId(); userId != "" {
		conds = append(conds, sqlb.Eq{platformpb.Member_UserId: userId})
	}

	return conds
}

// List implements IMember.
func (m *Members) List(ctx context.Context,
	req *platformpb.ListMemberRequest) (*platformpb.ListMemberResponse, error) {

	conds := listConditions(req)

	builder := m.selectQuery(req.GetPage())
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	szlog.Debug("[members] query: ", query, " args: ", args)

	members, err := m.storage.CollectRows(ctx, builder, platformpb.ScanMember)
	if err != nil {
		return nil, err
	}

	var total int64
	if req.GetPage().GetTotal() {
		total, err = m.total(ctx, conds)
		if err != nil {
			return nil, err
		}
	}

	return &platformpb.ListMemberResponse{Members: members, Total: total}, nil
}

// total counts the rows matching the list conditions.
func (m *Members) total(
	ctx context.Context, conds []sqlb.Sqlizer,
) (int64, error) {
	builder := sqlb.CountBuilder(m.storage)
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	var total int64
	if err := m.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

// Create implements IMember.
func (m *Members) Create(ctx context.Context,
	member *platformpb.Member) (*platformpb.Member, error) {

	access, err := accessValue(member.GetPartnerAccess())
	if err != nil {
		return nil, err
	}

	member.Id = szrand.NewUUID(prefix.Member)
	query := sqlb.InsertReturning(m.storage, sqlb.M{
		platformpb.Member_Id:            member.GetId(),
		platformpb.Member_UserId:        member.GetUserId(),
		platformpb.Member_TenantId:      member.GetTenantId(),
		platformpb.Member_Roles:         fromRoles(member.GetRoles()),
		platformpb.Member_PartnerAccess: access,
	}, platformpb.MemberColumns()...)

	return m.storage.CollectOneRow(ctx, query,
		platformpb.ScanOneMember)
}

// Delete implements IMember.
func (m *Members) Delete(ctx context.Context, id string) error {
	return m.storage.Delete(ctx, id)
}

// Get implements IMember.
func (m *Members) Get(
	ctx context.Context, id string) (*platformpb.Member, error) {

	builder := m.selectQuery(nil).Where(sqlb.Eq{platformpb.Member_Id: id})
	return m.storage.Select(ctx, builder, platformpb.ScanOneMember)
}

// Update implements IMember. It replaces the roles and the partner access
// of a member, the only fields that can change.
func (m *Members) Update(ctx context.Context, member *platformpb.Member) error {
	access, err := accessValue(member.GetPartnerAccess())
	if err != nil {
		return err
	}

	query := sqlb.UpdateBuilder(m.storage, member.GetId()).
		Set(platformpb.Member_Roles, fromRoles(member.GetRoles())).
		Set(platformpb.Member_PartnerAccess, access)

	_, err = m.storage.Exec(ctx, query)
	return err
}

// accessValue returns the proto JSON of access, NULL when unset.
func accessValue(access *typepb.PartnerAccess) (any, error) {
	if access == nil {
		return nil, nil
	}

	data, err := _marshalAccess.Marshal(access)
	if err != nil {
		return nil, fmt.Errorf("partner access: %w", err)
	}

	return string(data), nil
}

func (m *Members) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(m.storage, page,
		platformpb.MemberColumns()...)
}

// fromRoles converts roles to the INTEGER[] column value.
func fromRoles(roles []typepb.Role) []int32 {
	values := make([]int32, 0, len(roles))
	for _, role := range roles {
		values = append(values, int32(role))
	}

	return values
}
