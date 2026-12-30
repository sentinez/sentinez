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

// Package recapsrepo stores the monthly recaps of the tenants.
package recapsrepo

import (
	"context"
	"time"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// The summary column holds the proto JSON of the summary: fields by their
// proto name.
var _marshalSummary = protojson.MarshalOptions{UseProtoNames: true}

var _ analyticrepos.IRecap = (*Recaps)(nil)

// Recaps the repository of the recaps.
type Recaps struct {
	storage dbx.Database[analyticpb.Recap]
}

// New returns the repository of the table.AnalyticRecaps table.
func New(ctx context.Context,
	p dbx.Platform) (analyticrepos.IRecap, error) {
	storage, err := sqlb.Open[analyticpb.Recap](
		ctx,
		p,
		schema.AnalyticRecaps(),
	)
	if err != nil {
		return nil, err
	}

	return &Recaps{storage: storage}, nil
}

// Create implements IRecap.
func (r *Recaps) Create(ctx context.Context,
	model *analyticpb.Recap) (*analyticpb.Recap, error) {
	summary := model.GetSummary()
	if summary == nil {
		summary = &analyticpb.RecapSummary{}
	}

	data, err := _marshalSummary.Marshal(summary)
	if err != nil {
		return nil, err
	}

	row := sqlb.M{
		analyticpb.Recap_Id:          szrand.NewUUID(prefix.Recap),
		analyticpb.Recap_TenantId:    model.GetTenantId(),
		analyticpb.Recap_PeriodStart: model.GetPeriodStart().AsTime(),
		analyticpb.Recap_PeriodEnd:   model.GetPeriodEnd().AsTime(),
		analyticpb.Recap_Summary:     string(data),
	}

	return r.storage.CollectOneRow(ctx,
		sqlb.InsertReturning(r.storage, row, analyticpb.RecapColumns()...),
		analyticpb.ScanOneRecap)
}

// Get implements IRecap.
func (r *Recaps) Get(ctx context.Context,
	id string) (*analyticpb.Recap, error) {
	return r.selectOne(ctx, sqlb.Eq{analyticpb.Recap_Id: id})
}

// GetByPeriod implements IRecap.
func (r *Recaps) GetByPeriod(ctx context.Context, tenantId string,
	start time.Time) (*analyticpb.Recap, error) {
	return r.selectOne(ctx, sqlb.Eq{
		analyticpb.Recap_TenantId:    tenantId,
		analyticpb.Recap_PeriodStart: start.UTC(),
	})
}

// Recapped implements IRecap; it leaves the summaries where they are.
func (r *Recaps) Recapped(ctx context.Context, tenantIds []string,
	start time.Time) ([]string, error) {
	var recapped []string
	_, err := r.storage.CollectRows(ctx,
		sqlb.SelectBuilder(r.storage, nil, analyticpb.Recap_TenantId).
			Where(sqlb.Eq{
				analyticpb.Recap_TenantId:    tenantIds,
				analyticpb.Recap_PeriodStart: start.UTC(),
			}),
		func(rows dbx.Rows) ([]*analyticpb.Recap, error) {
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					return nil, err
				}
				recapped = append(recapped, id)
			}

			return nil, rows.Err()
		})

	return recapped, err
}

func (r *Recaps) selectOne(ctx context.Context,
	cond sqlb.Sqlizer) (*analyticpb.Recap, error) {
	return r.storage.Select(ctx, r.selectQuery().Where(cond),
		analyticpb.ScanOneRecap)
}

// List implements IRecap.
func (r *Recaps) List(ctx context.Context,
	req *analyticpb.ListRecapsRequest,
) ([]*analyticpb.Recap, int64, error) {
	cond := listCondition(req)

	models, err := r.storage.CollectRows(ctx,
		sqlb.LimitOffset(r.selectQuery(), req.GetPage()).
			Where(cond).
			OrderBy(analyticpb.Recap_PeriodStart+" DESC",
				analyticpb.Recap_Id),
		analyticpb.ScanRecap)
	if err != nil || !req.GetPage().GetTotal() {
		return models, 0, err
	}

	var total int64
	err = r.storage.Query(ctx,
		sqlb.CountBuilder(r.storage).Where(cond), &total)
	if err != nil {
		return nil, 0, err
	}

	return models, total, nil
}

// listCondition the condition of the filters of req, all of them.
func listCondition(req *analyticpb.ListRecapsRequest) sqlb.And {
	var conds sqlb.And
	if ids := req.GetTenantIds(); len(ids) > 0 {
		conds = append(conds, sqlb.Eq{analyticpb.Recap_TenantId: ids})
	}
	if year := int(req.GetYear()); year > 0 {
		from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
		conds = append(conds,
			sqlb.GtOrEq{analyticpb.Recap_PeriodStart: from},
			sqlb.Lt{analyticpb.Recap_PeriodStart: from.AddDate(1, 0, 0)})
	}

	return conds
}

func (r *Recaps) selectQuery() sqlb.SelectStmt {
	return sqlb.SelectBuilder(r.storage, nil, analyticpb.RecapColumns()...)
}
