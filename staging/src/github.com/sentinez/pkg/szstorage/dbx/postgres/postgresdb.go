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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jmoiron/sqlx"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/query"
	"github.com/sentinez/pkg/szstorage/storageutils"
	"github.com/sentinez/pkg/szstorage/storageutils/table"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ dbx.Database[typepb.Empty] = (*postgres[typepb.Empty])(nil)

var errMissingScan = errors.New("missing scan function")

var (
	_poolMu sync.Mutex
	_pool   atomic.Pointer[pgxpool.Pool]
)

// SyncFn creates or migrates the relation tableName through client.
type SyncFn func(ctx context.Context, client Client, table dbx.Table) error

// NoSync the SyncFn of a relation synced already, by its own repo.
func NoSync(context.Context, Client, dbx.Table) error {
	return nil
}

// New returns the Database of the table described by schema, synced on
// the way: the table, its missing columns and indexes are created.
func New[T any](ctx context.Context, conf *settingpb.Config,
	schema dbx.Schema) (dbx.Database[T], error) {

	return Open[T](ctx, conf, schema,
		func(ctx context.Context, client Client, table dbx.Table) error {
			return syncSchema(ctx, client, table, schema)
		})
}

// Open returns the Database of the relation of schema, on the shared
// pool, its timestamp columns those of schema, once sync created or
// migrated it; New with a sync of its own, for the relations syncSchema
// does not create (hypertables, views).
func Open[T any](ctx context.Context, conf *settingpb.Config,
	schema dbx.Schema, sync SyncFn) (dbx.Database[T], error) {

	tableName, err := TableName(conf, schema.Table)
	if err != nil {
		return nil, err
	}

	pool, err := getConnPool(conf)
	if err != nil {
		return nil, err
	}

	if err := sync(ctx, pool, tableName); err != nil {
		return nil, err
	}

	return &postgres[T]{
		client:    pool,
		tableName: tableName,
		createdAt: schema.CreatedAtColumn(),
		updatedAt: schema.UpdatedAtColumn(),
	}, nil
}

// TableName the name of the relation name in the database of conf: the
// one Open gives its Database.
func TableName(conf *settingpb.Config,
	name dbx.Table) (dbx.Table, error) {
	tableName := table.NewTable(conf, name)
	if !table.IsValidTableName(tableName) {
		return "", fmt.Errorf("invalid table name: %s", tableName)
	}

	return tableName, nil
}

type postgres[T any] struct {
	client    Client
	tableName dbx.Table
	createdAt string
	updatedAt string
}

// conn what runs the statements of ctx: its transaction, else the pool.
func (p *postgres[T]) conn(ctx context.Context) Client {
	if tx := txOf(ctx); tx != nil {
		return tx
	}

	return p.client
}

// Table implements dbx.Database.
func (p *postgres[T]) Table() dbx.Table {
	return p.tableName
}

// CreatedAt implements dbx.Database.
func (p *postgres[T]) CreatedAt() string {
	return p.createdAt
}

// UpdatedAt implements dbx.Database.
func (p *postgres[T]) UpdatedAt() string {
	return p.updatedAt
}

// Total implements dbx.Database.
func (p *postgres[T]) Total(ctx context.Context) (int64, error) {
	var total int64

	q := CountBuilder[T](p)
	if err := p.Query(ctx, q, &total); err != nil {
		return -1, err
	}

	return total, nil
}

// Insert implements dbx.Database, builder returns the inserted id.
func (p *postgres[T]) Insert(
	ctx context.Context, builder query.Query) (string, error) {

	stmt, args, err := p.build(ctx, builder)
	if err != nil {
		return "", err
	}

	var id string
	inserted := row{p.conn(ctx).QueryRow(ctx, stmt, args...)}
	if err := inserted.Scan(&id); err != nil {
		return "", err
	}

	return id, nil
}

// Select implements dbx.Database.
func (p *postgres[T]) Select(ctx context.Context,
	builder query.Query, scan dbx.ScanOneFn[T]) (*T, error) {
	return p.CollectOneRow(ctx, builder, scan)
}

// Delete implements dbx.Database.
func (p *postgres[T]) Delete(ctx context.Context, id string) error {
	_, err := p.Exec(ctx,
		sq.Delete(p.tableName.String()).Where(sq.Eq{"id": id}))
	return err
}

// CollectRows implements dbx.Executor.
func (p *postgres[T]) CollectRows(ctx context.Context,
	builder query.Query, scan dbx.ScanFn[T]) ([]*T, error) {

	if scan == nil {
		return nil, errMissingScan
	}

	stmt, args, err := p.build(ctx, builder)
	if err != nil {
		return nil, err
	}

	rows, err := p.conn(ctx).Query(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scan(rows)
}

// CollectOneRow implements dbx.Executor: szerror.ErrNotFound without a row.
func (p *postgres[T]) CollectOneRow(ctx context.Context,
	builder query.Query, scan dbx.ScanOneFn[T]) (*T, error) {

	if scan == nil {
		return nil, errMissingScan
	}

	stmt, args, err := p.build(ctx, builder)
	if err != nil {
		return nil, err
	}

	return scan(row{p.conn(ctx).QueryRow(ctx, stmt, args...)})
}

// Exec implements dbx.Executor.
func (p *postgres[T]) Exec(ctx context.Context,
	builder query.Query) (dbx.ExecResult, error) {

	stmt, args, err := p.build(ctx, builder)
	if err != nil {
		return nil, err
	}

	result, err := p.conn(ctx).Exec(ctx, stmt, args...)
	if err != nil {
		return nil, alreadyExists(err)
	}

	return result, nil
}

// Query implements dbx.Executor, every row is scanned into dest.
func (p *postgres[T]) Query(ctx context.Context,
	builder query.Query, dest ...any) error {

	stmt, args, err := p.build(ctx, builder)
	if err != nil {
		return err
	}

	rows, err := p.conn(ctx).Query(ctx, stmt, args...)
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

// build renders builder with $n placeholders.
func (p *postgres[T]) build(ctx context.Context,
	builder query.Query) (string, []any, error) {

	stmt, args, err := builder.ToSql()
	if err != nil {
		return "", nil, err
	}

	stmt = sqlx.Rebind(sqlx.DOLLAR, stmt)
	szlog.Debugf("postgres: in tx=%t exec: %s", txOf(ctx) != nil, stmt)

	return stmt, args, nil
}

// getConnPool returns the pool shared by every table, opened once; the
// lock is only taken until it is.
func getConnPool(conf *settingpb.Config) (*pgxpool.Pool, error) {
	if pool := _pool.Load(); pool != nil {
		return pool, nil
	}

	_poolMu.Lock()
	defer _poolMu.Unlock()

	if pool := _pool.Load(); pool != nil {
		return pool, nil
	}

	pool, err := storageutils.NewPgxPool(conf)
	if err != nil {
		return nil, err
	}

	_pool.Store(pool)

	return pool, nil
}
