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

package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szstorage/dbx"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ dbx.Transactor = (*Tx)(nil)

// txKey the key of the transaction of a context.
type txKey struct{}

// Tx runs functions in a transaction: every Database of this package joins
// the one of the context it is called with.
type Tx struct {
	begin func(ctx context.Context) (pgx.Tx, error)
}

// NewTX returns the Tx of the pool shared by the tables.
func NewTX(conf *settingpb.Config) *Tx {
	return &Tx{begin: func(ctx context.Context) (pgx.Tx, error) {
		pool, err := getConnPool(conf)
		if err != nil {
			return nil, err
		}

		return pool.Begin(ctx)
	}}
}

// Do implements dbx.Transactor. The transaction is rolled back too when fn
// panics.
func (t *Tx) Do(ctx context.Context,
	fn func(ctx context.Context) error) error {
	if txOf(ctx) != nil {
		return fn(ctx)
	}

	tx, err := t.begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	// a no-op once committed; it must end even when ctx is canceled
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}

// txOf the transaction of ctx, nil without.
func txOf(ctx context.Context) pgx.Tx {
	tx, _ := ctx.Value(txKey{}).(pgx.Tx)

	return tx
}

// notFound err, szerror.ErrNotFound when it is that of a missing row: the
// errors of the driver stay in this package.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return szerror.ErrNotFound
	}

	return err
}

// _uniqueViolation the SQLSTATE of a write breaking a unique index.
const _uniqueViolation = "23505"

// alreadyExists err, szerror.ErrAlreadyExists when it is a unique
// violation, the constraint kept in its message.
func alreadyExists(err error) error {
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == _uniqueViolation {
		return fmt.Errorf("%w: %s", szerror.ErrAlreadyExists,
			pgErr.ConstraintName)
	}

	return err
}

// row a pgx.Row whose missing row is szerror.ErrNotFound.
type row struct {
	pgx.Row
}

// Scan implements dbx.Row.
func (r row) Scan(dest ...any) error {
	return alreadyExists(notFound(r.Row.Scan(dest...)))
}
