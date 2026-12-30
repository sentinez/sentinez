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

// Package centraldatarepos declares what the business logic needs of the
// synced tables, of their changes and of the store that serves them; it
// imports no database, the packages below it implement it.
package centraldatarepos

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx"
	"google.golang.org/protobuf/proto"
)

// Table is a synced table.
type Table interface {
	// Name the table, ex: table.SecuritySecRules.
	Name() dbx.Table
	// List all the rows, as pointers to the model of the table.
	List(ctx context.Context) ([]proto.Message, error)
	// Get the row of id; szerror.ErrNotFound when there is none.
	Get(ctx context.Context, id string) (proto.Message, error)
}

// Change is the change of a row of a synced table.
type Change struct {
	Table dbx.Table
	// Op what changed the row, ex: INSERT.
	Op string
	Id string
}

// Subscription receives the changes of the synced tables.
type Subscription interface {
	// Next blocks until a change arrives or ctx ends; an error means the
	// subscription is over, and changes may have been missed.
	Next(ctx context.Context) (Change, error)
	Close(ctx context.Context) error
}

// Memory is the store the synced tables are served from, safe for
// concurrent use.
//
// Every write bumps a version, so a reader of Snapshot knows which
// changes the rows it holds already include.
type Memory interface {
	// Epoch identifies the content lineage of the versions: Reset changes
	// it, and the versions of two epochs are not comparable.
	Epoch() string
	// Version the number of writes since the last Reset.
	Version() uint64
	// Reset starts a new epoch at version 0, the rows are kept: the caller
	// reloads them.
	Reset() string
	// UpsertAt inserts the rows, pointers to the model of the table,
	// replacing those of the same id, all or none, and returns the version
	// of the write; the current one when there are no rows.
	UpsertAt(table dbx.Table, rows ...any) (uint64, error)
	// DeleteAt removes the row of id and returns the version of the write;
	// szerror.ErrNotFound when there is none.
	DeleteAt(table dbx.Table, id string) (uint64, error)
	// Row the row of id, szerror.ErrNotFound when there is none.
	Row(table dbx.Table, id string) (any, error)
	// Snapshot calls fn for every row of tables, ordered by table then id,
	// from one consistent view, and returns the version and epoch of that
	// view. A change published with a greater version in the same epoch
	// is not in the rows fn saw.
	Snapshot(tables []dbx.Table,
		fn func(table dbx.Table, row any) error) (uint64, string, error)
}
