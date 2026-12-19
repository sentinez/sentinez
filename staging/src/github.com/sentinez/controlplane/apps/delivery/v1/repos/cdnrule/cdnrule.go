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

// Package cdnrule stores the CDN rules in postgres.
package cdnrule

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

var _ deliveryrepos.ICDNRule = (*CDNRule)(nil)

// New the repository of the CDN rules of appConf.
func New(ctx context.Context,
	appConf *settingpb.Config) (deliveryrepos.ICDNRule, error) {
	storage, err := postgres.New[deliverypb.CDNRule](ctx, appConf,
		schema.DeliveryCDNRules())
	if err != nil {
		return nil, err
	}

	return &CDNRule{storage: storage}, nil
}

// CDNRule stores the CDN rules in sztable.DeliveryCDNRules.
type CDNRule struct {
	storage dbx.Database[deliverypb.CDNRule]
}

// List the rules matching the filters of req, and their total when
// req.page asks for it.
func (r *CDNRule) List(ctx context.Context,
	req *deliverypb.ListCDNRulesRequest,
) ([]*deliverypb.CDNRule, int64, error) {
	builder := buildListQuery(r.selectQuery(req.GetPage()), req)

	models, err := r.storage.CollectRows(ctx, builder,
		deliverypb.ScanCDNRule)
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
func (r *CDNRule) Create(ctx context.Context,
	model *deliverypb.CDNRule) (*deliverypb.CDNRule, error) {
	model.Id = szrand.NewUUID(szprefix.CDNRule)
	values := cdnRuleRow(model)
	query := postgres.InsertReturning(r.storage, values,
		deliverypb.CDNRuleColumns()...)

	return r.storage.CollectOneRow(ctx, query,
		deliverypb.ScanOneCDNRule)
}

// Delete removes the rule id.
func (r *CDNRule) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// Get the rule id.
func (r *CDNRule) Get(ctx context.Context,
	id string) (*deliverypb.CDNRule, error) {
	builder := r.selectQuery(nil).
		Where(sq.Eq{deliverypb.CDNRule_Id: id})

	return r.storage.Select(ctx, builder, deliverypb.ScanOneCDNRule)
}

// Update writes the columns of the fields of model paths names, as
// szprotobuf.ApplyMask returns them; a path of no column is skipped.
func (r *CDNRule) Update(ctx context.Context,
	model *deliverypb.CDNRule, paths []string) error {
	query := postgres.UpdateBuilder(r.storage, model.GetId()).
		SetMap(cdnRuleRow(model).Only(paths))

	_, err := r.storage.Exec(ctx, query)
	return err
}

// total counts the rows matching the list filters.
func (r *CDNRule) total(ctx context.Context,
	req *deliverypb.ListCDNRulesRequest) (int64, error) {
	builder := buildListQuery(postgres.CountBuilder(r.storage), req)

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *CDNRule) selectQuery(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(r.storage, page,
		deliverypb.CDNRuleColumns()...)
}

func buildListQuery(builder sq.SelectBuilder,
	req *deliverypb.ListCDNRulesRequest) sq.SelectBuilder {
	if ids := req.GetIds(); len(ids) > 0 {
		builder = builder.Where(sq.Eq{deliverypb.CDNRule_Id: ids})
	}

	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sq.Eq{deliverypb.CDNRule_OwnerResourceId: ids})
	}

	return builder
}

// cdnRuleRow the stored columns of model.
func cdnRuleRow(model *deliverypb.CDNRule) postgres.M {
	owner := model.GetOwner()
	return postgres.M{
		deliverypb.CDNRule_Id:              model.GetId(),
		deliverypb.CDNRule_Name:            model.GetName(),
		deliverypb.CDNRule_Description:     model.GetDescription(),
		deliverypb.CDNRule_Expr:            model.GetExpr(),
		deliverypb.CDNRule_Status:          model.GetStatus(),
		deliverypb.CDNRule_Priority:        model.GetPriority(),
		deliverypb.CDNRule_OwnerResourceId: owner.GetResourceId(),
		deliverypb.CDNRule_OwnerTenantId:   owner.GetTenantId(),
	}
}
