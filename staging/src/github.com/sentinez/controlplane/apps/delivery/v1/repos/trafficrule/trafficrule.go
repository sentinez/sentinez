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

// Package trafficrule stores the traffic rules in postgres.
package trafficrule

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	deliveryrepos "github.com/sentinez/controlplane/apps/delivery/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szdef/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ deliveryrepos.ITrafficRule = (*TrafficRule)(nil)

// New the repository of the traffic rules of appConf.
func New(ctx context.Context,
	appConf *settingpb.Config) (deliveryrepos.ITrafficRule, error) {
	storage, err := postgres.New[deliverypb.TrafficRule](ctx, appConf,
		schema.DeliveryTrafficRules())
	if err != nil {
		return nil, err
	}

	return &TrafficRule{storage: storage}, nil
}

// TrafficRule stores the traffic rules in sztable.DeliveryTrafficRules.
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
	model.Id = szrand.NewUUID(szprefix.TrafficRule)
	values, err := trafficRuleRow(model)
	if err != nil {
		return nil, err
	}

	query := postgres.InsertReturning(r.storage, values,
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
		Where(sq.Eq{deliverypb.TrafficRule_Id: id})

	return r.storage.Select(ctx, builder, deliverypb.ScanOneTrafficRule)
}

// Update writes the columns of the fields of model paths names, as
// szprotobuf.ApplyMask returns them; a path of no column is skipped.
func (r *TrafficRule) Update(ctx context.Context,
	model *deliverypb.TrafficRule, paths []string) error {
	values, err := trafficRuleRow(model)
	if err != nil {
		return err
	}

	query := postgres.UpdateBuilder(r.storage, model.GetId()).
		SetMap(values.Only(paths))

	_, err = r.storage.Exec(ctx, query)
	return err
}

// total counts the rows matching the list filters.
func (r *TrafficRule) total(ctx context.Context,
	req *deliverypb.ListTrafficRulesRequest) (int64, error) {
	builder := buildListQuery(postgres.CountBuilder(r.storage), req)

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *TrafficRule) selectQuery(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(r.storage, page,
		deliverypb.TrafficRuleColumns()...)
}

func buildListQuery(builder sq.SelectBuilder,
	req *deliverypb.ListTrafficRulesRequest) sq.SelectBuilder {
	if ids := req.GetIds(); len(ids) > 0 {
		builder = builder.Where(sq.Eq{deliverypb.TrafficRule_Id: ids})
	}

	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sq.Eq{deliverypb.TrafficRule_OwnerResourceId: ids})
	}

	return builder
}

// trafficRuleRow the stored columns of model.
func trafficRuleRow(model *deliverypb.TrafficRule) (postgres.M, error) {
	params, err := postgres.ProtoJSON(model.GetActionParams())
	if err != nil {
		return nil, err
	}

	owner := model.GetOwner()
	return postgres.M{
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
