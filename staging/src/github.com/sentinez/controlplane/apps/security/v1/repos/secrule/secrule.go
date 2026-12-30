// Copyright 2025 Sentinéz Labs.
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

package secrule

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	securityrepos "github.com/sentinez/controlplane/apps/security/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

func New(ctx context.Context,
	p dbx.Platform) (securityrepos.ISecRule, error) {
	storage, err := sqlb.Open[securitypb.SecRule](
		ctx,
		p,
		schema.SecuritySecRules(),
	)
	if err != nil {
		return nil, err
	}

	return &SecRule{
		storage: storage,
	}, nil
}

type SecRule struct {
	storage dbx.Database[securitypb.SecRule]
}

func buildListQuery(builder sqlb.SelectStmt,
	req *securitypb.ListSecRulesRequest) sqlb.SelectStmt {
	if len(req.GetIds()) > 0 {
		builder = builder.Where(sqlb.Eq{securitypb.SecRule_Id: req.GetIds()})
	}
	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sqlb.Eq{securitypb.SecRule_OwnerResourceId: ids})
	}
	return builder
}

func (r *SecRule) List(ctx context.Context,
	req *securitypb.ListSecRulesRequest,
) ([]*securitypb.SecRule, int64, error) {
	builder := r.selectQuery(req.GetPage())
	builder = buildListQuery(builder, req)

	var total int64
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, 0, err
	}
	szlog.Debug("[security.secrules] query: ", query, " args: ", args)

	models, err := r.storage.CollectRows(ctx, builder, securitypb.ScanSecRule)
	if err != nil {
		return nil, 0, err
	}

	if req.GetPage().GetTotal() {
		total, err = r.total(ctx, req)
		if err != nil {
			return nil, 0, err
		}
	}

	return models, total, nil
}

// total counts the rows matching the list filters.
func (r *SecRule) total(
	ctx context.Context, req *securitypb.ListSecRulesRequest,
) (int64, error) {
	builder := buildListQuery(
		sqlb.CountBuilder(r.storage), req)

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *SecRule) Create(ctx context.Context,
	model *securitypb.SecRule) (*securitypb.SecRule, error) {
	model.Id = szrand.NewUUID(prefix.SecRule)
	values, err := secRuleRow(model)
	if err != nil {
		return nil, err
	}

	query := sqlb.InsertReturning(r.storage, values,
		securitypb.SecRuleColumns()...)

	return r.storage.CollectOneRow(ctx, query,
		securitypb.ScanOneSecRule)
}

func (r *SecRule) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

func (r *SecRule) Get(
	ctx context.Context,
	id string,
) (*securitypb.SecRule, error) {
	builder := r.selectQuery(nil).Where(sqlb.Eq{securitypb.SecRule_Id: id})
	return r.storage.Select(ctx, builder, securitypb.ScanOneSecRule)
}

// Update writes the columns of the fields of model paths names, as
// protobuf.ApplyMask returns them; a path of no column is skipped.
func (r *SecRule) Update(ctx context.Context, model *securitypb.SecRule,
	paths []string) error {

	values, err := secRuleRow(model)
	if err != nil {
		return err
	}

	query := sqlb.UpdateBuilder(r.storage, model.GetId()).
		SetMap(values.Only(paths))

	_, err = r.storage.Exec(ctx, query)
	return err
}

// secRuleRow the stored columns of model.
func secRuleRow(model *securitypb.SecRule) (sqlb.M, error) {
	params, err := sqlb.ProtoJSON(model.GetActionParams())
	if err != nil {
		return nil, err
	}

	return sqlb.M{
		securitypb.SecRule_Id:              model.GetId(),
		securitypb.SecRule_Name:            model.GetName(),
		securitypb.SecRule_Description:     model.GetDescription(),
		securitypb.SecRule_Expr:            model.GetExpr(),
		securitypb.SecRule_Status:          model.GetStatus(),
		securitypb.SecRule_Priority:        model.GetPriority(),
		securitypb.SecRule_Action:          model.GetAction(),
		securitypb.SecRule_ActionParams:    params,
		securitypb.SecRule_OwnerResourceId: model.GetOwner().GetResourceId(),
		securitypb.SecRule_OwnerTenantId:   model.GetOwner().GetTenantId(),
	}, nil
}

func (r *SecRule) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(r.storage, page,
		securitypb.SecRuleColumns()...)
}
