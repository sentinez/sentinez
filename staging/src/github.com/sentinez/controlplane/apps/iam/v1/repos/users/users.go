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

package usersrepo

import (
	"context"

	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szdef/szprefix"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/sqlb"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var (
	_ iamrepos.IUser = (*Users)(nil)
)

func New(ctx context.Context,
	p dbx.Platform) (iamrepos.IUser, error) {
	storage, err := sqlb.Open[iampb.User](ctx, p, schema.IAMUsers())
	if err != nil {
		return nil, err
	}

	return &Users{
		storage: storage,
	}, nil
}

type Users struct {
	storage dbx.Database[iampb.User]
}

// listConditions maps the filters of the request to WHERE conditions. A
// user matches a filter when it has any of the listed values (IN), and
// it must match every filter that is set.
func listConditions(req *iampb.ListUsersRequest) []sqlb.Sqlizer {
	var conds []sqlb.Sqlizer

	if ids := req.GetIds(); len(ids) != 0 {
		conds = append(conds, sqlb.Eq{iampb.User_Id: ids})
	}

	if emails := req.GetEmails(); len(emails) != 0 {
		conds = append(conds, sqlb.Eq{iampb.User_Email: emails})
	}

	return conds
}

// List implements IUser.
func (u *Users) List(ctx context.Context,
	req *iampb.ListUsersRequest) (*iampb.ListUsersResponse, error) {

	conds := listConditions(req)

	builder := u.selectQuery(req.GetPage())
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	var total int64

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	szlog.Debug("[users] query: ", query, " args: ", args)

	users, err := u.storage.CollectRows(ctx, builder, iampb.ScanUser)
	if err != nil {
		return nil, err
	}

	if req.GetPage().GetTotal() {
		total, err = u.total(ctx, conds)
		if err != nil {
			return nil, err
		}
	}

	return &iampb.ListUsersResponse{Users: users, Total: total}, nil
}

// total counts the rows matching the list conditions.
func (u *Users) total(
	ctx context.Context, conds []sqlb.Sqlizer,
) (int64, error) {
	builder := sqlb.CountBuilder(u.storage)
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	var total int64
	if err := u.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

// Create implements IUser.
func (u *Users) Create(ctx context.Context,
	user *iampb.User) (*iampb.User, error) {

	user.Id = szrand.NewUUID(szprefix.User)
	query := sqlb.InsertReturning(u.storage, sqlb.M{
		iampb.User_Id:           user.GetId(),
		iampb.User_Email:        user.GetEmail(),
		iampb.User_FullName:     user.GetFullName(),
		iampb.User_ControlPlane: user.GetControlPlane(),
	}, iampb.UserColumns()...)

	return u.storage.CollectOneRow(ctx, query,
		iampb.ScanOneUser)
}

// Delete implements IUser.
func (u *Users) Delete(ctx context.Context, id string) error {
	return u.storage.Delete(ctx, id)
}

// Get implements IUser.
func (u *Users) Get(ctx context.Context, id string) (*iampb.User, error) {
	builder := u.selectQuery(nil).Where(sqlb.Eq{iampb.User_Id: id})
	return u.storage.Select(ctx, builder, iampb.ScanOneUser)
}

// GetByEmail implements IUser. It returns szerror.ErrNotFound if no user
// owns the email.
func (u *Users) GetByEmail(
	ctx context.Context, email string) (*iampb.User, error) {

	builder := u.selectQuery(nil).Where(sqlb.Eq{iampb.User_Email: email})

	return u.storage.CollectOneRow(ctx, builder, iampb.ScanOneUser)
}

// Update implements IUser.
func (u *Users) Update(ctx context.Context, user *iampb.User) error {

	query := sqlb.UpdateBuilder(u.storage, user.GetId())

	if user.GetEmail() != "" {
		query = query.Set(iampb.User_Email, user.GetEmail())
	}

	if user.GetFullName() != "" {
		query = query.Set(iampb.User_FullName, user.GetFullName())
	}

	_, err := u.storage.Exec(ctx, query)
	if err != nil {
		return err
	}

	return nil
}

func (u *Users) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(u.storage, page,
		iampb.UserColumns()...)
}
