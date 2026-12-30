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

package accrepos

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var (
	_ iamrepos.IAccount = (*Accounts)(nil)
)

func New(ctx context.Context,
	p dbx.Platform) (iamrepos.IAccount, error) {

	storage, err := sqlb.Open[iamrepos.AccountX](ctx, p, schema.IAMAccounts())
	if err != nil {
		return nil, err
	}

	return &Accounts{
		storage: storage,
	}, nil
}

type Accounts struct {
	storage dbx.Database[iamrepos.AccountX]
}

// nolint:funlen
func buildListQuery(builder sqlb.SelectStmt,
	req *iampb.ListAccountsRequest) sqlb.SelectStmt {

	if len(req.GetIds()) > 0 {
		builder = builder.Where(sqlb.Eq{iampb.Account_Id: req.GetIds()})
	}

	if len(req.GetEmails()) > 0 {
		builder = builder.Where(sqlb.Eq{iampb.Account_Email: req.GetEmails()})
	}

	if len(req.GetUserIds()) > 0 {
		builder = builder.Where(sqlb.Eq{iampb.Account_UserId: req.GetUserIds()})
	}

	if len(req.GetUsernames()) > 0 {
		builder = builder.Where(
			sqlb.Eq{iampb.Account_Username: req.GetUsernames()})
	}

	return builder
}

// nolint:funlen
func (acc *Accounts) List(ctx context.Context,
	req *iampb.ListAccountsRequest) (*iampb.ListAccountsResponse, error) {

	builder := acc.selectQuery(req.GetPage())
	builder = buildListQuery(builder, req)

	accounts, err := acc.storage.CollectRows(ctx, builder, scan)
	if err != nil {
		return nil, err
	}

	var resp iampb.ListAccountsResponse
	for _, account := range accounts {
		resp.Accounts = append(resp.Accounts, &iampb.AccountResponse{
			Id:       account.GetId(),
			Username: account.GetUsername(),
			Email:    account.GetEmail(),
			UserId:   account.GetUserId(),
			Provider: account.GetProvider(),
			Metadata: account.GetMetadata(),
		})
	}

	if req.GetPage().GetTotal() {
		resp.Total, err = acc.storage.Total(ctx)
		if err != nil {
			return nil, err
		}
	}

	return &resp, nil
}

// GetByUsernameOrEmail implements IAccount. It matches accounts of any
// provider, so use it for existence checks only; to authenticate, look the
// account up with GetByProvider.
func (acc *Accounts) GetByUsernameOrEmail(ctx context.Context,
	input string) (*iamrepos.AccountX, error) {

	return acc.getOne(ctx, usernameOrEmail(input))
}

// GetByProvider implements IAccount.
func (acc *Accounts) GetByProvider(ctx context.Context,
	provider iampb.Provider, input string) (*iamrepos.AccountX, error) {

	return acc.getOne(ctx, sqlb.And{
		sqlb.Eq{iampb.Account_Provider: provider},
		usernameOrEmail(input),
	})
}

// GetByProviderUserId implements IAccount.
func (acc *Accounts) GetByProviderUserId(ctx context.Context,
	provider iampb.Provider,
	providerUserId string) (*iamrepos.AccountX, error) {

	return acc.getOne(ctx, sqlb.Eq{
		iampb.Account_Provider:       provider,
		iampb.Account_ProviderUserId: providerUserId,
	})
}

// GetByUserId implements IAccount.
func (acc *Accounts) GetByUserId(ctx context.Context,
	provider iampb.Provider, userId string) (*iamrepos.AccountX, error) {

	return acc.getOne(ctx, sqlb.Eq{
		iampb.Account_Provider: provider,
		iampb.Account_UserId:   userId,
	})
}

// DeleteByUserId implements IAccount.
func (acc *Accounts) DeleteByUserId(
	ctx context.Context, userId string) error {

	query := sqlb.Delete(acc.storage.Table()).
		Where(sqlb.Eq{iampb.Account_UserId: userId})

	_, err := acc.storage.Exec(ctx, query)
	return err
}

func usernameOrEmail(input string) sqlb.Or {
	return sqlb.Or{
		sqlb.Eq{iampb.Account_Username: input},
		sqlb.Eq{iampb.Account_Email: input},
	}
}

// getOne returns the account matching where, szerror.ErrNotFound if there is
// none.
func (acc *Accounts) getOne(ctx context.Context,
	where sqlb.Sqlizer) (*iamrepos.AccountX, error) {

	return acc.storage.CollectOneRow(ctx,
		acc.selectQuery(nil).Where(where), scanOne)
}

// Create implements IAccount.
func (acc *Accounts) Create(ctx context.Context,
	account *iamrepos.AccountX) (*iamrepos.AccountX, error) {

	account.Id = szrand.NewUUID(prefix.Account)

	query := sqlb.InsertBuilder(acc.storage, sqlb.M{
		iampb.Account_Id:             account.GetId(),
		iampb.Account_Credentials:    account.GetCredentials(),
		iampb.Account_Username:       account.GetUsername(),
		iampb.Account_Email:          account.GetEmail(),
		iampb.Account_UserId:         account.GetUserId(),
		iampb.Account_PasswordHash:   account.GetPasswordHash(),
		iampb.Account_Provider:       account.GetProvider(),
		iampb.Account_ProviderUserId: account.GetProviderUserId(),
	})

	_, err := acc.storage.Insert(ctx, query)
	if err != nil {
		return nil, err
	}

	return account, nil
}

// Delete implements IAccount.
func (acc *Accounts) Delete(ctx context.Context, id string) error {
	return acc.storage.Delete(ctx, id)
}

// Get implements IAccount.
func (acc *Accounts) Get(ctx context.Context,
	id string) (*iamrepos.AccountX, error) {
	builder := acc.selectQuery(nil).Where(sqlb.Eq{iampb.Account_Id: id})
	return acc.storage.Select(ctx, builder, scanOne)
}

// Update implements IAccount.
// nolint:funlen
func (acc *Accounts) Update(ctx context.Context,
	account *iamrepos.AccountX) error {

	query := sqlb.UpdateBuilder(acc.storage, account.GetId())

	if account.GetEmail() != "" {
		query = query.Set(iampb.Account_Email, account.GetEmail())
	}

	if account.GetUsername() != "" {
		query = query.Set(iampb.Account_Username, account.GetUsername())
	}

	if account.GetPasswordHash() != "" {
		query = query.Set(iampb.Account_PasswordHash, account.GetPasswordHash())
	}

	if account.GetUserId() != "" {
		query = query.Set(iampb.Account_UserId, account.GetUserId())
	}

	if len(account.GetCredentials()) != 0 {
		query = query.Set(iampb.Account_Credentials, account.GetCredentials())
	}

	if account.GetProvider() != iampb.Provider_PROVIDER_UNSPECIFIED {
		query = query.Set(iampb.Account_Provider, account.GetProvider())
	}

	if account.GetProviderUserId() != "" {
		query = query.Set(
			iampb.Account_ProviderUserId, account.GetProviderUserId())
	}

	_, err := acc.storage.Exec(ctx, query)
	if err != nil {
		return err
	}

	return nil
}

func (acc *Accounts) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(acc.storage, page,
		iampb.AccountColumns()...)
}

func scan(rows dbx.Rows) ([]*iamrepos.AccountX, error) {
	var accounts []*iamrepos.AccountX
	for rows.Next() {
		account, err := scanOne(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

func scanOne(row dbx.Row) (*iamrepos.AccountX, error) {
	account, err := iampb.ScanOneAccount(row)
	if err != nil {
		return nil, err
	}

	return &iamrepos.AccountX{Account: account}, nil
}
