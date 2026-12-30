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

// Package timescale is the eventstore.Engine of TimescaleDB: an event table
// is a hypertable, its views are continuous aggregates.
package timescale

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	dbxts "github.com/sentinez/common/szstorage/dbx/platform/timescale"
	tshistogram "github.com/sentinez/common/szstorage/dbx/platform/timescale/histogram"
	"github.com/sentinez/common/szstorage/dbx/query"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var (
	_ eventstore.Engine = (*Engine)(nil)
	_ eventstore.Source = (*source)(nil)
	_ eventstore.Views  = views{}

	errTimeColumn = errors.New("time column must hold unix milliseconds")
)

// Engine the eventstore.Engine of the TimescaleDB of conf.
type Engine struct {
	db *postgres.Platform
}

// New returns the Engine of the database of conf.
func New(conf *settingpb.Config) *Engine {
	return &Engine{db: postgres.New(conf)}
}

// Dialect implements eventstore.Engine.
func (e *Engine) Dialect() eventstore.Dialect {
	return Dialect{}
}

// Open implements eventstore.Engine: the hypertable of ts, synced on the
// way.
func (e *Engine) Open(ctx context.Context,
	ts dbx.TimeSeries) (eventstore.Source, error) {
	ht, err := dbxts.Hypertable{
		Schema:        ts.Schema,
		TimeColumn:    ts.TimeColumn,
		ChunkInterval: ts.Partition,
		Retention:     ts.Retention,
		Compression:   ts.Compression,
	}.Normalized()
	if err != nil {
		return nil, err
	}
	if !ht.MillisTime() {
		return nil, fmt.Errorf("%s: %w", ts.Schema.Table, errTimeColumn)
	}

	db, err := dbxts.New[struct{}](ctx, e.db, ht)
	if err != nil {
		return nil, err
	}

	return &source{platform: e.db, ht: ht, db: db,
		table: eventstore.Table{Name: db.Table(),
			TimeColumn: ht.TimeColumn, Read: readEvents}}, nil
}

// source the events of a hypertable.
type source struct {
	platform *postgres.Platform
	ht       dbxts.Hypertable
	db       dbx.Database[struct{}]
	// table the events table, built once.
	table eventstore.Table
}

// Table implements eventstore.Source.
func (s *source) Table() eventstore.Table {
	return s.table
}

// Insert implements eventstore.Source.
func (s *source) Insert(ctx context.Context, columns []string,
	rows [][]any) error {
	b, err := sqlb.InsertRowsBuilder(s.db, columns, rows,
		func(row []any) ([]any, error) { return row, nil })
	if err != nil {
		return err
	}

	_, err = s.db.Exec(ctx, b.Suffix(s.ht.OnConflictDoNothing()))

	return err
}

// Rows implements eventstore.Source.
func (s *source) Rows(ctx context.Context, q query.Query,
	scan func(dbx.Rows) error) error {
	_, err := s.db.CollectRows(ctx, q,
		func(rows dbx.Rows) ([]*struct{}, error) { return nil, scan(rows) })

	return err
}

// Row implements eventstore.Source.
func (s *source) Row(ctx context.Context, q query.Query,
	scan func(dbx.Row) error) error {
	_, err := s.db.CollectOneRow(ctx, q,
		func(row dbx.Row) (*struct{}, error) { return nil, scan(row) })

	return err
}

// Delete implements eventstore.Source.
func (s *source) Delete(ctx context.Context, id string) error {
	return s.db.Delete(ctx, id)
}

// OpenViews implements eventstore.Source: the continuous aggregates of def.
func (s *source) OpenViews(ctx context.Context, def eventstore.ViewDef,
	levels []histogram.Interval) (eventstore.Views, error) {
	opened, err := tshistogram.NewViews(ctx, s.platform, tshistogram.ViewDef{
		Source:     s.ht,
		Name:       def.Name,
		GroupBy:    def.GroupBy,
		Aggregates: aggregates(def.Parts),
	}, levels)
	if err != nil {
		return nil, err
	}

	return views{views: opened}, nil
}

// views the eventstore.Views of continuous aggregates.
type views struct {
	views *tshistogram.Views
}

// Best implements eventstore.Views.
func (v views) Best(w histogram.Window,
	now time.Time) (eventstore.Table, bool) {
	table, ok := v.views.Best(w, now)

	return viewTable(table, ok)
}

// At implements eventstore.Views.
func (v views) At(w histogram.Window) (eventstore.Table, bool) {
	table, ok := v.views.At(w.Interval)

	return viewTable(table, ok)
}

func viewTable(name dbx.Table, ok bool) (eventstore.Table, bool) {
	if !ok {
		return eventstore.Table{}, false
	}

	return eventstore.Table{Name: name, TimeColumn: dbxts.BucketColumn,
		Rolled: true, Read: readView}, true
}

// aggregate the column of a view holding p.
func aggregate(p eventstore.Part) dbxts.Aggregate {
	return dbxts.Aggregate{Fn: dbxts.AggFn(p.Fn), Expr: p.Expr, As: p.As}
}

// aggregates those of parts.
func aggregates(parts []eventstore.Part) []dbxts.Aggregate {
	aggs := make([]dbxts.Aggregate, 0, len(parts))
	for _, p := range parts {
		aggs = append(aggs, aggregate(p))
	}

	return aggs
}

// readEvents the SQL of p over events.
func readEvents(p eventstore.Part) string {
	return aggregate(p).SQL()
}

// readView the SQL of p over rows of a view.
func readView(p eventstore.Part) string {
	return aggregate(p).MergedSQL()
}
