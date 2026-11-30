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
	"strconv"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ chart.Reader = (*Reader)(nil)

// Reader the chart.Reader of an event hypertable.
type Reader struct {
	spec    Spec
	catalog chart.Catalog
	db      dbx.Database[chart.Row]
	hist    *tshistogram.Histogram
}

// Open returns the Reader of the table of spec, which must exist (synced
// by its repo), and of its histogram.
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

	return &Reader{spec: spec, catalog: spec.catalog(), db: db,
		hist: hist}, nil
}

// ChartCatalog implements chart.Reader.
func (r *Reader) ChartCatalog() chart.Catalog {
	return r.catalog
}

// ChartRows implements chart.Reader: the most frequent values of the group
// first, then their rows, both of the events; a count over time no filter
// narrows is read of the views of the histogram.
func (r *Reader) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	st, err := r.spec.statement(req.Plan)
	if err != nil {
		return nil, err
	}

	if r.inViews(req, st) {
		return r.fromViews(ctx, req, st)
	}

	return r.fromEvents(ctx, req, st)
}

// inViews whether the views of the histogram hold the rows of req.
func (r *Reader) inViews(req *chart.Request, st *statement) bool {
	return req.Plan.Metric == analyticpb.ChartMetric_CHART_METRIC_COUNT &&
		req.OverTime() && len(req.Events.Matches) == 0 &&
		(st.group == nil || st.group.Expr == r.spec.Key)
}

// fromViews the rows of the views of the histogram.
func (r *Reader) fromViews(ctx context.Context, req *chart.Request,
	st *statement) (*chart.Rows, error) {
	split := st.group != nil
	points, err := r.hist.Totals(ctx, req.Window, req.Events.ResourceIds,
		split)
	if err != nil {
		return nil, err
	}

	rows := make([]*chart.Row, 0, len(points))
	for _, pt := range points {
		key, total := "", float64(pt.Total)
		if split {
			key = strconv.Itoa(int(pt.Key))
		}
		rows = append(rows, &chart.Row{
			Millis: pt.Time.UnixMilli(), Key: &key, Value: &total})
	}

	if !split {
		return &chart.Rows{Keys: []string{""}, Rows: rows}, nil
	}

	return chart.Fold(rows, st.limit), nil
}

// fromEvents the rows of the events of req.
func (r *Reader) fromEvents(ctx context.Context, req *chart.Request,
	st *statement) (*chart.Rows, error) {
	b, err := eventsql.Where(postgres.SelectBuilder(r.db, nil), req.Events,
		r.spec.Columns)
	if err != nil {
		return nil, err
	}

	keys, err := r.keys(ctx, b, st)
	if err != nil || len(keys) == 0 {
		return &chart.Rows{}, err
	}

	rows, err := r.db.CollectRows(ctx,
		seriesQuery(b, st, r.bucket(req), keys), scanRows)
	if err != nil {
		return nil, err
	}

	return &chart.Rows{Keys: keys, Rows: rows}, nil
}

// bucket the SQL of the start of the bucket of an event.
func (r *Reader) bucket(req *chart.Request) string {
	if !req.OverTime() {
		return _noBucket
	}

	return r.spec.Hypertable.TimeBucket(req.Window.Bucket())
}

// keys the keys of the series of p, among the rows of b: the empty one
// when they are not split.
func (r *Reader) keys(ctx context.Context, b sq.SelectBuilder,
	st *statement) ([]string, error) {
	if st.group == nil {
		return []string{""}, nil
	}

	rows, err := r.db.CollectRows(ctx, topQuery(b, st), scanKeys)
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
