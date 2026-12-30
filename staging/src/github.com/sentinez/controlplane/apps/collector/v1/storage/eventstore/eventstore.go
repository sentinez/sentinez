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

// Package eventstore is the port of the storage of the analytic events: the
// table of a kind of events, its views (rollups of the events per time
// bucket) and the few SQL expressions that differ per engine. The repos of
// the collector are written on it; an engine (see eventstore/timescale)
// implements it.
package eventstore

import (
	"context"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/common/szstorage/dbx/query"
)

// Engine a database holding the event tables.
type Engine interface {
	// Dialect the SQL the engine speaks.
	Dialect() Dialect
	// Open the Source of the events of ts, its table created, or synced,
	// on the way.
	Open(ctx context.Context, ts dbx.TimeSeries) (Source, error)
}

// Source the events of one table.
type Source interface {
	// Table the table of the events.
	Table() Table
	// Insert writes the rows of columns; a row whose id and time are
	// stored already is skipped.
	Insert(ctx context.Context, columns []string, rows [][]any) error
	// Rows runs q, its rows scanned by scan.
	Rows(ctx context.Context, q query.Query, scan func(dbx.Rows) error) error
	// Row runs q, its row scanned by scan; szerror.ErrNotFound without one.
	Row(ctx context.Context, q query.Query, scan func(dbx.Row) error) error
	// Delete the event of id.
	Delete(ctx context.Context, id string) error
	// OpenViews creates, or syncs, the views of def, one per level; levels
	// are the narrowest first.
	OpenViews(ctx context.Context, def ViewDef,
		levels []histogram.Interval) (Views, error)
}

// Collect the rows of q, scanned by scan.
func Collect[T any](ctx context.Context, s Source, q query.Query,
	scan dbx.ScanFn[T]) ([]*T, error) {
	var rows []*T
	err := s.Rows(ctx, q, func(r dbx.Rows) (err error) {
		rows, err = scan(r)

		return err
	})

	return rows, err
}

// ScanEach the rows left in rows, each scanned into its T by scan.
func ScanEach[T any](rows dbx.Rows, scan func(*T) error) ([]*T, error) {
	var scanned []*T
	for rows.Next() {
		row := new(T)
		if err := scan(row); err != nil {
			return nil, err
		}
		scanned = append(scanned, row)
	}

	return scanned, rows.Err()
}

// One the row of q, scanned by scan.
func One[T any](ctx context.Context, s Source, q query.Query,
	scan dbx.ScanOneFn[T]) (*T, error) {
	var one *T
	err := s.Row(ctx, q, func(r dbx.Row) (err error) {
		one, err = scan(r)

		return err
	})

	return one, err
}

// AggFn is an aggregate function whose values merge: that of two sets of
// rows gives the one of both, so the views of wider buckets are made of
// those of narrower ones.
type AggFn string

const (
	Count AggFn = "count"
	Sum   AggFn = "sum"
	Min   AggFn = "min"
	Max   AggFn = "max"
)

// Part is a column of a view: Fn of Expr over the events of a bucket, held
// under As.
type Part struct {
	Fn   AggFn
	Expr string
	As   string
}

// Total the part every view holds: the number of events of a row.
var Total = Part{Fn: Count, Expr: "*", As: "total"}

// ViewDef the views of a rollup, one per level: grouped by the bucket, the
// owner of the events, then GroupBy.
type ViewDef struct {
	// Name of the views among those of the events, none when empty.
	Name    string
	GroupBy []string
	// Parts the columns of the views, Total aside.
	Parts []Part
}

// Table is what the rows of a query are read from: the events, or a view
// of them.
type Table struct {
	Name dbx.Table
	// TimeColumn the time of a row: that of an event, or the start of the
	// bucket of a view.
	TimeColumn string
	// Rolled whether the rows are those of a view: TimeColumn holds the
	// start of their bucket.
	Rolled bool
	// Read the SQL of a Part over a group of the rows.
	Read func(Part) string
}

// Views are those of a ViewDef, one per level.
type Views interface {
	// Best the view of the widest buckets making those of w, whose rows are
	// kept at now; false when none holds them.
	Best(w histogram.Window, now time.Time) (Table, bool)
	// At the view of the buckets of w, false when there is none.
	At(w histogram.Window) (Table, bool)
}
