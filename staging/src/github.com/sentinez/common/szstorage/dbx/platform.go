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

package dbx

import (
	"context"
	"time"
)

// Platform a database: what differs from one to another. The typed
// Database of a table is made of it by package sqlb, so another database
// is another Platform, the repositories staying as they are.
type Platform interface {
	// Transactor runs functions in a transaction of the database.
	Transactor
	// Name the name of the platform, ex: postgres.
	Name() string
	// Dialect the SQL of the platform.
	Dialect() Dialect
	// Conn runs statements, in the transaction of their context if any.
	Conn() Conn
	// Table the name in the database of the relation name.
	Table(name Table) (Table, error)
	// Sync creates the table named table of schema, or adds what it
	// misses: its columns and indexes.
	Sync(ctx context.Context, table Table, schema Schema) error
}

// Conn runs the statements of a Platform. A missing row is
// szerror.ErrNotFound, a taken unique value szerror.ErrAlreadyExists.
type Conn interface {
	Exec(ctx context.Context, sql string, args ...any) (ExecResult, error)
	Query(ctx context.Context, sql string, args ...any) (Cursor, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
}

// Cursor the Rows of a query, to close once read.
type Cursor interface {
	Rows
	Close()
}

// Dialect the SQL of a Platform, where databases differ. The statements
// are written with ? placeholders.
type Dialect interface {
	// Rebind the ? placeholders of sql as the platform takes them.
	Rebind(sql string) string
	// SQLType the name of t.
	SQLType(t ColumnType) string
	// Value v as the database takes it.
	Value(v any) any
	// Returning the clause of a write returning columns of its rows.
	Returning(columns ...string) string
	// Upsert the clause of an insert updating columns, key excluded, and
	// the updatedAt column when a row of the same key exists.
	Upsert(key string, columns []string, updatedAt string) string
	// ContainsFold the condition holding when column contains substring,
	// whatever the case.
	ContainsFold(column, substring string) (string, []any)
	// JSONContains the condition holding when the JSON column contains
	// the JSON document.
	JSONContains(column, document string) (string, []any)
	// Now the current instant.
	Now() string
	// After the instant d from now.
	After(d time.Duration) (string, []any)
	// With the prefix of a statement running another one first, the ?
	// of the prefix, in one round trip; name names it.
	With(name string) string
}
