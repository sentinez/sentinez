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

package sqlb

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/query"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ dbx.Database[typepb.Empty] = (*database[typepb.Empty])(nil)

var errMissingScan = errors.New("missing scan function")

type database[T any] struct {
	platform  string
	conn      dbx.Conn
	dialect   dbx.Dialect
	table     dbx.Table
	createdAt string
	updatedAt string
}

// Table implements dbx.Database.
func (d *database[T]) Table() dbx.Table {
	return d.table
}

// Dialect implements dbx.Database.
func (d *database[T]) Dialect() dbx.Dialect {
	return d.dialect
}

// CreatedAt implements dbx.Database.
func (d *database[T]) CreatedAt() string {
	return d.createdAt
}

// UpdatedAt implements dbx.Database.
func (d *database[T]) UpdatedAt() string {
	return d.updatedAt
}

// Total implements dbx.Database.
func (d *database[T]) Total(ctx context.Context) (int64, error) {
	var total int64

	if err := d.Query(ctx, CountBuilder(d), &total); err != nil {
		return -1, err
	}

	return total, nil
}

// Insert implements dbx.Database, builder returns the inserted id.
func (d *database[T]) Insert(
	ctx context.Context, builder query.Query) (string, error) {

	stmt, args, err := d.build(builder)
	if err != nil {
		return "", err
	}

	var id string
	if err := d.conn.QueryRow(ctx, stmt, args...).Scan(&id); err != nil {
		return "", err
	}

	return id, nil
}

// Select implements dbx.Database.
func (d *database[T]) Select(ctx context.Context,
	builder query.Query, scan dbx.ScanOneFn[T]) (*T, error) {
	return d.CollectOneRow(ctx, builder, scan)
}

// Delete implements dbx.Database.
func (d *database[T]) Delete(ctx context.Context, id string) error {
	_, err := d.Exec(ctx,
		sq.Delete(d.table.String()).Where(sq.Eq{_idColumn: id}))

	return err
}

// CollectRows implements dbx.Executor.
func (d *database[T]) CollectRows(ctx context.Context,
	builder query.Query, scan dbx.ScanFn[T]) ([]*T, error) {

	if scan == nil {
		return nil, errMissingScan
	}

	stmt, args, err := d.build(builder)
	if err != nil {
		return nil, err
	}

	rows, err := d.conn.Query(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scan(rows)
}

// CollectOneRow implements dbx.Executor: szerror.ErrNotFound without a row.
func (d *database[T]) CollectOneRow(ctx context.Context,
	builder query.Query, scan dbx.ScanOneFn[T]) (*T, error) {

	if scan == nil {
		return nil, errMissingScan
	}

	stmt, args, err := d.build(builder)
	if err != nil {
		return nil, err
	}

	return scan(d.conn.QueryRow(ctx, stmt, args...))
}

// Exec implements dbx.Executor.
func (d *database[T]) Exec(ctx context.Context,
	builder query.Query) (dbx.ExecResult, error) {

	stmt, args, err := d.build(builder)
	if err != nil {
		return nil, err
	}

	return d.conn.Exec(ctx, stmt, args...)
}

// Query implements dbx.Executor, every row is scanned into dest.
func (d *database[T]) Query(ctx context.Context,
	builder query.Query, dest ...any) error {

	stmt, args, err := d.build(builder)
	if err != nil {
		return err
	}

	rows, err := d.conn.Query(ctx, stmt, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
	}

	return rows.Err()
}

// build renders builder with the placeholders of the platform.
func (d *database[T]) build(builder query.Query) (string, []any, error) {
	stmt, args, err := builder.ToSql()
	if err != nil {
		return "", nil, err
	}

	stmt = d.dialect.Rebind(stmt)
	szlog.Debugf("%s: exec: %s", d.platform, stmt)

	return stmt, args, nil
}
