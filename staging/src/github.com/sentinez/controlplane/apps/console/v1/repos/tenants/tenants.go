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

package tenantrepo

import (
	"context"

	consolerepos "github.com/sentinez/controlplane/apps/console/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szdef/szprefix"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/sqlb"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ consolerepos.ITenant = (*Tenants)(nil)

func New(ctx context.Context,
	p dbx.Platform) (consolerepos.ITenant, error) {
	storage, err := sqlb.Open[consolepb.Tenant](ctx, p, schema.Tenants())
	if err != nil {
		return nil, err
	}

	return &Tenants{
		storage: storage,
	}, nil
}

type Tenants struct {
	storage dbx.Database[consolepb.Tenant]
}

// List implements ITenant.
func (t *Tenants) List(ctx context.Context,
	req *consolepb.ListTenantRequest) (*consolepb.ListTenantResponse, error) {

	conds := listConditions(t.storage.Dialect(), req)

	builder := t.selectQuery(req.GetPage())
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	szlog.Debug("[tenants] query: ", query, " args: ", args)

	tenants, err := t.storage.CollectRows(ctx, builder, consolepb.ScanTenant)
	if err != nil {
		return nil, err
	}

	var total int64
	if req.GetPage().GetTotal() {
		total, err = t.total(ctx, conds)
		if err != nil {
			return nil, err
		}
	}

	return &consolepb.ListTenantResponse{Tenants: tenants, Total: total}, nil
}

// total counts the rows matching the list conditions.
func (t *Tenants) total(
	ctx context.Context, conds []sqlb.Sqlizer,
) (int64, error) {
	builder := sqlb.CountBuilder(t.storage)
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	var total int64
	if err := t.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

// listConditions maps the filters of the request to WHERE conditions,
// all of them must match.
func listConditions(d dbx.Dialect,
	req *consolepb.ListTenantRequest) []sqlb.Sqlizer {
	var conds []sqlb.Sqlizer

	if req.GetPlan() != typepb.Plan_PLAN_UNSPECIFIED {
		conds = append(conds, sqlb.Eq{consolepb.Tenant_Plan: req.GetPlan()})
	}

	// a slice becomes id IN (...)
	if ids := req.GetIds(); len(ids) != 0 {
		conds = append(conds, sqlb.Eq{consolepb.Tenant_Id: ids})
	}

	if name := req.GetName(); name != "" {
		conds = append(conds,
			sqlb.ContainsFold(d, consolepb.Tenant_Name, name))
	}

	return conds
}

// Upsert inserts tenant under its own id, or updates its name and plan
// when the id exists; the description is left as it is.
func (t *Tenants) Upsert(ctx context.Context, tenant *consolepb.Tenant) error {
	query := sqlb.UpsertBuilder(t.storage, sqlb.M{
		consolepb.Tenant_Id:   tenant.GetId(),
		consolepb.Tenant_Name: tenant.GetName(),
		consolepb.Tenant_Plan: tenant.GetPlan(),
	})

	_, err := t.storage.Insert(ctx, query)
	return err
}

// Create implements ITenant.
func (t *Tenants) Create(ctx context.Context,
	tenant *consolepb.Tenant) (*consolepb.Tenant, error) {

	tenant.Id = szrand.NewUUID(szprefix.Tenant)
	query := sqlb.InsertReturning(t.storage, tenantRow(tenant),
		consolepb.TenantColumns()...)

	return t.storage.CollectOneRow(ctx, query,
		consolepb.ScanOneTenant)
}

// Delete implements ITenant.
func (t *Tenants) Delete(ctx context.Context, id string) error {
	return t.storage.Delete(ctx, id)
}

// Get implements ITenant.
func (t *Tenants) Get(
	ctx context.Context, id string) (*consolepb.Tenant, error) {

	builder := t.selectQuery(nil).Where(sqlb.Eq{consolepb.Tenant_Id: id})
	return t.storage.Select(ctx, builder, consolepb.ScanOneTenant)
}

// Update implements ITenant: it writes the columns of the fields of
// tenant paths names, as szprotobuf.ApplyMask returns them; a path of no
// column is skipped.
func (t *Tenants) Update(ctx context.Context, tenant *consolepb.Tenant,
	paths []string) error {

	query := sqlb.UpdateBuilder(t.storage, tenant.GetId()).
		SetMap(tenantRow(tenant).Only(paths))

	_, err := t.storage.Exec(ctx, query)
	return err
}

// tenantRow the stored columns of tenant.
func tenantRow(tenant *consolepb.Tenant) sqlb.M {
	return sqlb.M{
		consolepb.Tenant_Id:          tenant.GetId(),
		consolepb.Tenant_Name:        tenant.GetName(),
		consolepb.Tenant_Description: tenant.GetDescription(),
		consolepb.Tenant_Plan:        tenant.GetPlan(),
	}
}

func (t *Tenants) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(t.storage, page,
		consolepb.TenantColumns()...)
}
