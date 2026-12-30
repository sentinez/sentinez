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

// Package sqlb makes the dbx.Database of a table of any dbx.Platform, and
// builds its statements: what the repositories use, whatever the database.
package sqlb

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx"
)

// SyncFn creates or migrates the relation table through conn.
type SyncFn func(ctx context.Context, conn dbx.Conn, table dbx.Table) error

// NoSync the SyncFn of a relation synced already, by its own repo.
func NoSync(context.Context, dbx.Conn, dbx.Table) error {
	return nil
}

// Open returns the Database of the table of p described by schema, synced
// on the way: the table, its missing columns and indexes are created.
func Open[T any](ctx context.Context,
	p dbx.Platform, schema dbx.Schema) (dbx.Database[T], error) {

	return OpenWith[T](ctx, p, schema,
		func(ctx context.Context, _ dbx.Conn, table dbx.Table) error {
			return p.Sync(ctx, table, schema)
		})
}

// OpenWith is Open with a sync of its own, for the relations Platform.Sync
// does not create (hypertables, views); the timestamp columns of the
// Database are those of schema.
func OpenWith[T any](ctx context.Context, p dbx.Platform,
	schema dbx.Schema, sync SyncFn) (dbx.Database[T], error) {

	table, err := p.Table(schema.Table)
	if err != nil {
		return nil, err
	}

	if err := sync(ctx, p.Conn(), table); err != nil {
		return nil, err
	}

	return &database[T]{
		platform:  p.Name(),
		conn:      p.Conn(),
		dialect:   p.Dialect(),
		table:     table,
		createdAt: schema.CreatedAtColumn(),
		updatedAt: schema.UpdatedAtColumn(),
	}, nil
}
