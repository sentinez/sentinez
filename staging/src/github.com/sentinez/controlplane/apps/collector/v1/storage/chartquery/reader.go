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

package chartquery

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/chart"
)

var _ chart.Reader = (*Reader)(nil)

// Reader the chart.Reader of an event hypertable.
type Reader struct {
	spec    Spec
	catalog chart.Catalog
	src     es.Source
	// rollups the views the charts read, the cheapest first.
	rollups []rollup
}

// source is the rows the queries of a chart read: those of a view, else the
// events.
type source struct {
	dialect es.Dialect
	rows    sq.SelectBuilder
	// agg the SQL of the value of a group of rows.
	agg string
	// bucket the SQL of the start of the bucket of a row, in millis.
	bucket string
}

// Open returns the Reader of the events of spec, held by src; the views
// of its Rollups are created, or synced, by src on the way.
func Open(ctx context.Context, spec Spec,
	src es.Source) (*Reader, error) {
	rollups, err := spec.openRollups(ctx, src)
	if err != nil {
		return nil, err
	}

	return &Reader{spec: spec, catalog: spec.catalog(), src: src,
		rollups: rollups}, nil
}

// ChartCatalog implements chart.Reader.
func (r *Reader) ChartCatalog() chart.Catalog {
	return r.catalog
}

// ChartKeys implements chart.Reader.
func (r *Reader) ChartKeys(ctx context.Context,
	req *chart.Request) ([]string, error) {
	st, src, err := r.read(req)
	if err != nil {
		return nil, err
	}

	return r.keys(ctx, src, st)
}

// ChartRows implements chart.Reader: the values of the group of the greatest
// values first, unless req names them, then their rows.
func (r *Reader) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	st, src, err := r.read(req)
	if err != nil {
		return nil, err
	}

	keys := req.Keys
	if keys == nil {
		keys, err = r.keys(ctx, src, st)
	}
	if err != nil || len(keys) == 0 {
		return &chart.Rows{}, err
	}

	rows, err := es.Collect(ctx, r.src,
		seriesQuery(src, st, keys), scanRows)
	if err != nil {
		return nil, err
	}

	return &chart.Rows{Keys: keys, Rows: rows}, nil
}

// read the statement of req, and the rows it is computed of.
func (r *Reader) read(req *chart.Request) (*statement, *source, error) {
	st, err := r.spec.statement(req.Plan)
	if err != nil {
		return nil, nil, err
	}

	src, err := r.source(req, st, time.Now())

	return st, src, err
}

// source the rows of req: those of the first view holding what st needs, the
// events when none does (fields of several Rollups, buckets of seconds).
func (r *Reader) source(req *chart.Request, st *statement,
	now time.Time) (*source, error) {
	table := r.src.Table()
	if view, ok := r.view(req, st, now); ok {
		table = view
	}

	cols := r.spec.Columns
	cols.MatchedTime = table.TimeColumn
	b, err := eventsql.Where(sq.Select().From(table.Name.String()),
		req.Events, cols)
	if err != nil {
		return nil, err
	}

	d := cols.Dialect
	bucket := d.Cast("0", dbx.Int8)
	if req.OverTime {
		bucket = d.Bucket(req.Window.Bucket(), table.TimeColumn)
	}

	return &source{dialect: d, rows: b,
		agg: st.agg(table, d), bucket: bucket}, nil
}

// view the first view holding what st needs, in the buckets of req; false
// when none does.
func (r *Reader) view(req *chart.Request, st *statement,
	now time.Time) (es.Table, bool) {
	for _, roll := range r.rollups {
		if !roll.covers(st) {
			continue
		}
		if table, ok := roll.views.Best(req.Window, now); ok {
			return table, true
		}
	}

	return es.Table{}, false
}

// keys the keys of the series of st, among the rows of src: the empty one
// when they are not split.
func (r *Reader) keys(ctx context.Context, src *source,
	st *statement) ([]string, error) {
	if st.group == nil {
		return []string{""}, nil
	}

	rows, err := es.Collect(ctx, r.src, topQuery(src, st), scanKeys)
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, *row.Key)
	}

	return keys, nil
}

// scanKeys scans the rows of a topQuery.
func scanKeys(rows dbx.Rows) ([]*chart.Row, error) {
	return es.ScanEach(rows, func(r *chart.Row) error {
		r.Key = new(string)

		return rows.Scan(r.Key)
	})
}

// scanRows scans the rows of a seriesQuery.
func scanRows(rows dbx.Rows) ([]*chart.Row, error) {
	return es.ScanEach(rows, func(r *chart.Row) error {
		return rows.Scan(&r.Millis, &r.Key, &r.Value)
	})
}
