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

// Package waitingroomrule stores the waiting room rules in postgres.
package waitingroomrule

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

var _ deliveryrepos.IWaitingRoomRule = (*WaitingRoomRule)(nil)

// New the repository of the waiting room rules of appConf.
func New(ctx context.Context,
	appConf *settingpb.Config) (deliveryrepos.IWaitingRoomRule, error) {
	storage, err := postgres.New[deliverypb.WaitingRoomRule](ctx, appConf,
		schema.DeliveryWaitingRoomRules())
	if err != nil {
		return nil, err
	}

	return &WaitingRoomRule{storage: storage}, nil
}

// WaitingRoomRule stores the waiting room rules in
// sztable.DeliveryWaitingRoomRules.
type WaitingRoomRule struct {
	storage dbx.Database[deliverypb.WaitingRoomRule]
}

// List the rules matching the filters of req, and their total when
// req.page asks for it.
func (r *WaitingRoomRule) List(ctx context.Context,
	req *deliverypb.ListWaitingRoomRulesRequest,
) ([]*deliverypb.WaitingRoomRule, int64, error) {
	builder := buildListQuery(r.selectQuery(req.GetPage()), req)

	models, err := r.storage.CollectRows(ctx, builder,
		deliverypb.ScanWaitingRoomRule)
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
func (r *WaitingRoomRule) Create(ctx context.Context,
	model *deliverypb.WaitingRoomRule) (*deliverypb.WaitingRoomRule, error) {
	model.Id = szrand.NewUUID(szprefix.WaitingRoomRule)
	values := waitingRoomRuleRow(model)
	query := postgres.InsertReturning(r.storage, values,
		deliverypb.WaitingRoomRuleColumns()...)

	return r.storage.CollectOneRow(ctx, query,
		deliverypb.ScanOneWaitingRoomRule)
}

// Delete removes the rule id.
func (r *WaitingRoomRule) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// Get the rule id.
func (r *WaitingRoomRule) Get(ctx context.Context,
	id string) (*deliverypb.WaitingRoomRule, error) {
	builder := r.selectQuery(nil).
		Where(sq.Eq{deliverypb.WaitingRoomRule_Id: id})

	return r.storage.Select(ctx, builder, deliverypb.ScanOneWaitingRoomRule)
}

// Update writes the columns of the fields of model paths names, as
// szprotobuf.ApplyMask returns them; a path of no column is skipped.
func (r *WaitingRoomRule) Update(ctx context.Context,
	model *deliverypb.WaitingRoomRule, paths []string) error {
	query := postgres.UpdateBuilder(r.storage, model.GetId()).
		SetMap(waitingRoomRuleRow(model).Only(paths))

	_, err := r.storage.Exec(ctx, query)
	return err
}

// total counts the rows matching the list filters.
func (r *WaitingRoomRule) total(ctx context.Context,
	req *deliverypb.ListWaitingRoomRulesRequest) (int64, error) {
	builder := buildListQuery(postgres.CountBuilder(r.storage), req)

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *WaitingRoomRule) selectQuery(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(r.storage, page,
		deliverypb.WaitingRoomRuleColumns()...)
}

func buildListQuery(builder sq.SelectBuilder,
	req *deliverypb.ListWaitingRoomRulesRequest) sq.SelectBuilder {
	if ids := req.GetIds(); len(ids) > 0 {
		builder = builder.Where(sq.Eq{deliverypb.WaitingRoomRule_Id: ids})
	}

	if ids := req.GetResourceIds(); len(ids) > 0 {
		builder = builder.Where(
			sq.Eq{deliverypb.WaitingRoomRule_OwnerResourceId: ids})
	}

	return builder
}

// waitingRoomRuleRow the stored columns of model.
func waitingRoomRuleRow(model *deliverypb.WaitingRoomRule) postgres.M {
	owner := model.GetOwner()
	return postgres.M{
		deliverypb.WaitingRoomRule_Id:              model.GetId(),
		deliverypb.WaitingRoomRule_Name:            model.GetName(),
		deliverypb.WaitingRoomRule_Description:     model.GetDescription(),
		deliverypb.WaitingRoomRule_Expr:            model.GetExpr(),
		deliverypb.WaitingRoomRule_Status:          model.GetStatus(),
		deliverypb.WaitingRoomRule_Priority:        model.GetPriority(),
		deliverypb.WaitingRoomRule_MaxConcurrent:   model.GetMaxConcurrent(),
		deliverypb.WaitingRoomRule_SessionDuration: model.GetSessionDuration(),
		deliverypb.WaitingRoomRule_RefreshInterval: model.GetRefreshInterval(),
		deliverypb.WaitingRoomRule_Message:         model.GetMessage(),
		deliverypb.WaitingRoomRule_OwnerResourceId: owner.GetResourceId(),
		deliverypb.WaitingRoomRule_OwnerTenantId:   owner.GetTenantId(),
	}
}
