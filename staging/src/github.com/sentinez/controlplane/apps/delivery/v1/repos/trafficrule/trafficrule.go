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

// Package trafficrule stores the traffic rules in sqlb.
package trafficrule

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	deliveryrepos "github.com/sentinez/controlplane/apps/delivery/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ deliveryrepos.ITrafficRule = (*TrafficRule)(nil)

// New the repository of the traffic rules in p.
func New(ctx context.Context,
	p dbx.Platform) (deliveryrepos.ITrafficRule, error) {
	storage, err := sqlb.Open[deliverypb.TrafficRule](
		ctx,
		p,
		schema.DeliveryTrafficRules(),
	)
	if err != nil {
		return nil, err
	}

	return &TrafficRule{storage: storage}, nil
}

// TrafficRule stores the traffic rules in table.DeliveryTrafficRules.
type TrafficRule struct {
	storage dbx.Database[deliverypb.TrafficRule]
}

// List the rules matching the filters of req, and their total when
// req.page asks for it.
func (r *TrafficRule) List(ctx context.Context,
	req *deliverypb.ListTrafficRulesRequest,
) ([]*deliverypb.TrafficRule, int64, error) {
	builder := buildListQuery(r.selectQuery(req.GetPage()), req)

	models, err := r.storage.CollectRows(ctx, builder,
		deliverypb.ScanTrafficRule)
	if err != nil {
		return nil, 0, err
	}

	if !req.GetPage().GetTotal() {
		return models, 0, nil
	}

	total, err := r.total(ctx, req)
	if err != nil {
		return nil, 0, err
	}

	return models, total, nil
}

// Create stores model under a new id.
func (r *TrafficRule) Create(ctx context.Context,
	model *deliverypb.TrafficRule) (*deliverypb.TrafficRule, error) {
	model.Id = szrand.NewUUID(prefix.TrafficRule)
	values, err := trafficRuleRow(model)
	if err != nil {
		return nil, err
	}

	query := sqlb.InsertReturning(r.storage, values,
		deliverypb.TrafficRuleColumns()...)

	return r.storage.CollectOneRow(ctx, query,
		deliverypb.ScanOneTrafficRule)
}

// Delete removes the rule id.
func (r *TrafficRule) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// Get the rule id.
func (r *TrafficRule) Get(ctx context.Context,
	id string) (*deliverypb.TrafficRule, error) {
	builder := r.selectQuery(nil).
		Where(sqlb.Eq{deliverypb.TrafficRule_Id: id})

	return r.storage.Select(ctx, builder, deliverypb.ScanOneTrafficRule)
}

// Update writes the columns of the fields of model paths names, as
// protobuf.ApplyMask returns them; a path of no column is skipped.
func (r *TrafficRule) Update(ctx context.Context,
	model *deliverypb.TrafficRule, paths []string) error {
	values, err := trafficRuleRow(model)
	if err != nil {
		return err
	}

	query := sqlb.UpdateBuilder(r.storage, model.GetId()).
		SetMap(values.Only(paths))

	_, err = r.storage.Exec(ctx, query)
	return err
}

// total counts the rows matching the list filters.
func (r *TrafficRule) total(ctx context.Context,
	req *deliverypb.ListTrafficRulesRequest) (int64, error) {
	builder := buildListQuery(sqlb.CountBuilder(r.storage), req)

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *TrafficRule) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(r.storage, page,
		deliverypb.TrafficRuleColumns()...)
}

func buildListQuery(builder sqlb.SelectStmt,
	req *deliverypb.ListTrafficRulesRequest) sqlb.SelectStmt {
	if ids := req.GetIds(); len(ids) > 0 {
		builder = builder.Where(sqlb.Eq{deliverypb.TrafficRule_Id: ids})
	}

	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sqlb.Eq{deliverypb.TrafficRule_OwnerResourceId: ids})
	}

	return builder
}

// trafficRuleRow the stored columns of model.
func trafficRuleRow(model *deliverypb.TrafficRule) (sqlb.M, error) {
	params, err := sqlb.ProtoJSON(model.GetActionParams())
	if err != nil {
		return nil, err
	}

	owner := model.GetOwner()
	return sqlb.M{
		deliverypb.TrafficRule_Id:              model.GetId(),
		deliverypb.TrafficRule_Name:            model.GetName(),
		deliverypb.TrafficRule_Description:     model.GetDescription(),
		deliverypb.TrafficRule_Expr:            model.GetExpr(),
		deliverypb.TrafficRule_Status:          model.GetStatus(),
		deliverypb.TrafficRule_Priority:        model.GetPriority(),
		deliverypb.TrafficRule_Action:          model.GetAction(),
		deliverypb.TrafficRule_ActionParams:    params,
		deliverypb.TrafficRule_OwnerResourceId: owner.GetResourceId(),
		deliverypb.TrafficRule_OwnerTenantId:   owner.GetTenantId(),
	}, nil
}
