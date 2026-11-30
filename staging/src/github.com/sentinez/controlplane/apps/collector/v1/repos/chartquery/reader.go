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
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ chart.Reader = (*Reader)(nil)

// Reader the chart.Reader of an event hypertable.
type Reader struct {
	spec    Spec
	catalog chart.Catalog
	db      dbx.Database[chart.Row]
	// rollups the views the charts read, the cheapest first.
	rollups []rollup
}

// source is the rows the queries of a chart read: those of a view, else the
// events.
type source struct {
	rows sq.SelectBuilder
	// agg the SQL of the value of a group of rows.
	agg string
	// bucket the SQL of the start of the bucket of a row, in millis.
	bucket string
}

// Open returns the Reader of the table of spec, which must exist (synced
// by its repo), and of its histogram; the views of its Rollups are synced on
// the way.
func Open(ctx context.Context, conf *settingpb.Config, spec Spec,
	hist *tshistogram.Histogram) (*Reader, error) {
	ht, err := spec.Hypertable.Normalized()
	if err != nil {
		return nil, err
	}
	spec.Hypertable = ht

	db, err := postgres.Open[chart.Row](ctx, conf,
		dbx.Schema{Table: ht.Schema.Table}, postgres.NoSync)
	if err != nil {
		return nil, err
	}

	rollups, err := spec.openRollups(ctx, conf, hist)
	if err != nil {
		return nil, err
	}

	return &Reader{spec: spec, catalog: spec.catalog(), db: db,
		rollups: rollups}, nil
}

// ChartCatalog implements chart.Reader.
func (r *Reader) ChartCatalog() chart.Catalog {
	return r.catalog
}

// ChartRows implements chart.Reader: the values of the group of the greatest
// values first, then their rows.
func (r *Reader) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	st, err := r.spec.statement(req.Plan)
	if err != nil {
		return nil, err
	}

	src, err := r.source(req, st, time.Now())
	if err != nil {
		return nil, err
	}

	keys, err := r.keys(ctx, src, st)
	if err != nil || len(keys) == 0 {
		return &chart.Rows{}, err
	}

	rows, err := r.db.CollectRows(ctx,
		seriesQuery(src, st, keys), scanRows)
	if err != nil {
		return nil, err
	}

	return &chart.Rows{Keys: keys, Rows: rows}, nil
}

// source the rows of req: those of the first view holding what st needs, the
// events when none does (fields of several Rollups, buckets of seconds).
func (r *Reader) source(req *chart.Request, st *statement,
	now time.Time) (*source, error) {
	table, column := r.db.Table(), r.spec.Hypertable.TimeColumn
	aggSQL := timescale.Aggregate.SQL
	if view, ok := r.view(req, st, now); ok {
		table, column = view, timescale.BucketColumn
		aggSQL = timescale.Aggregate.MergedSQL
	}

	cols := r.spec.Columns
	cols.MatchedTime = column
	b, err := eventsql.Where(sq.Select().From(table.String()), req.Events,
		cols)
	if err != nil {
		return nil, err
	}

	bucket := _noBucket
	if req.OverTime {
		bucket = r.spec.Hypertable.BucketOf(req.Window.Bucket(), column)
	}

	return &source{rows: b, agg: st.agg(aggSQL), bucket: bucket}, nil
}

// view the first view holding what st needs, in the buckets of req; false
// when none does.
func (r *Reader) view(req *chart.Request, st *statement,
	now time.Time) (dbx.Table, bool) {
	for _, roll := range r.rollups {
		if !roll.covers(st) {
			continue
		}
		if table, ok := roll.views.Best(req.Window, now); ok {
			return table, true
		}
	}

	return "", false
}

// keys the keys of the series of st, among the rows of src: the empty one
// when they are not split.
func (r *Reader) keys(ctx context.Context, src *source,
	st *statement) ([]string, error) {
	if st.group == nil {
		return []string{""}, nil
	}

	rows, err := r.db.CollectRows(ctx, topQuery(src, st), scanKeys)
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
	var scanned []*chart.Row
	for rows.Next() {
		r := &chart.Row{Key: new(string)}
		if err := rows.Scan(r.Key); err != nil {
			return nil, err
		}
		scanned = append(scanned, r)
	}

	return scanned, rows.Err()
}

// scanRows scans the rows of a seriesQuery.
func scanRows(rows dbx.Rows) ([]*chart.Row, error) {
	var scanned []*chart.Row
	for rows.Next() {
		r := &chart.Row{}
		if err := rows.Scan(&r.Millis, &r.Key, &r.Value); err != nil {
			return nil, err
		}
		scanned = append(scanned, r)
	}

	return scanned, rows.Err()
}
