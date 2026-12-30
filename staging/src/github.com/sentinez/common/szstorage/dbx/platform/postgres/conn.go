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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/sentinez/common/szstorage/dbx"
)

var _ dbx.Conn = conn{}

// client runs statements: the pool, or a transaction.
type client interface {
	Exec(ctx context.Context, sql string,
		args ...any) (pgconn.CommandTag, error)

	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// conn the dbx.Conn of a Platform: the statements of a context run in its
// transaction, else on the pool.
type conn struct {
	platform *Platform
}

// Exec implements dbx.Conn.
func (c conn) Exec(ctx context.Context,
	sql string, args ...any) (dbx.ExecResult, error) {

	on, err := c.client(ctx)
	if err != nil {
		return nil, err
	}

	result, err := on.Exec(ctx, sql, args...)
	if err != nil {
		return nil, alreadyExists(err)
	}

	return result, nil
}

// Query implements dbx.Conn.
func (c conn) Query(ctx context.Context,
	sql string, args ...any) (dbx.Cursor, error) {

	on, err := c.client(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := on.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// QueryRow implements dbx.Conn.
func (c conn) QueryRow(ctx context.Context,
	sql string, args ...any) dbx.Row {

	on, err := c.client(ctx)
	if err != nil {
		return failedRow{err: err}
	}

	return row{on.QueryRow(ctx, sql, args...)}
}

func (c conn) client(ctx context.Context) (client, error) {
	if tx := txOf(ctx); tx != nil {
		return tx, nil
	}

	return c.platform.pool()
}

// failedRow the row of a query that could not run.
type failedRow struct{ err error }

// Scan implements dbx.Row.
func (r failedRow) Scan(...any) error { return r.err }
