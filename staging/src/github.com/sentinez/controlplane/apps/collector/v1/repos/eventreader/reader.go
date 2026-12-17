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

// Package eventreader reads an event hypertable: the list of its events,
// their histogram and their top values, bound once to the table, its
// columns and its filters.
package eventreader

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery/tschartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/apps/collector/v1/repos/topvalues"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var (
	_ collectorrepos.TopValuer = (*Reader[struct{}])(nil)
	_ chart.Reader             = (*Reader[struct{}])(nil)
)

// Spec describes the Reader of the events T of a hypertable.
type Spec[T any] struct {
	Hypertable timescale.Hypertable
	// Key an INTEGER column of the hypertable the histogram splits the
	// counts by, besides the resource, ex: the http status; none when
	// empty.
	Key string
	// Columns those the filters apply to; their Fields are the ones a
	// match filters and a top value counts, in this order.
	Columns eventsql.Columns
	// Measures the numeric fields a chart aggregates.
	Measures []chartquery.Measure
	// Rollups the views the charts read, the cheapest first.
	Rollups []chartquery.Rollup
	// Select the columns of an event, in the order Scan reads them: the
	// generated <Event>Columns().
	Select []string
	// Scan reads the rows of Select into events: the generated
	// Scan<Event>.
	Scan dbx.ScanFn[T]
	// ScanOne reads one row of Select into an event: the generated
	// ScanOne<Event>.
	ScanOne func(dbx.Row) (*T, error)
	// Values the values of an event, in the order of Select: the
	// generated <Event>Values.
	Values func(*T) ([]any, error)
	// IdColumn the column of the id of an event.
	IdColumn string
}

// Reader the events T of a hypertable, and their histogram and top
// values.
type Reader[T any] struct {
	spec      Spec[T]
	db        dbx.Database[T]
	histogram *tshistogram.Histogram
	topValues *topvalues.Reader
	charts    *chartquery.Reader
}

// New returns the Reader of spec, its hypertable and the views of its
// histogram synced on the way.
func New[T any](ctx context.Context, conf *settingpb.Config,
	spec Spec[T]) (*Reader[T], error) {
	db, err := timescale.New[T](ctx, conf, spec.Hypertable)
	if err != nil {
		return nil, err
	}

	hist, err := tshistogram.New(ctx, conf, tshistogram.Spec{
		Source: spec.Hypertable,
		Key:    spec.Key,
	})
	if err != nil {
		return nil, err
	}

	top, err := topvalues.Open(ctx, conf, spec.Hypertable.Schema.Table,
		spec.Columns)
	if err != nil {
		return nil, err
	}

	charts, err := openCharts(ctx, conf, spec, hist)
	if err != nil {
		return nil, err
	}

	return &Reader[T]{spec: spec, db: db, histogram: hist, topValues: top,
		charts: charts}, nil
}

// openCharts the chart reader of the events of spec, stored in its
// hypertable, of histogram hist.
func openCharts[T any](ctx context.Context, conf *settingpb.Config,
	spec Spec[T], hist *tshistogram.Histogram) (*chartquery.Reader, error) {
	store, err := tschartquery.New(ctx, conf, spec.Hypertable, hist)
	if err != nil {
		return nil, err
	}

	return chartquery.Open(ctx, chartquery.Spec{
		Columns:  spec.Columns,
		Measures: spec.Measures,
		Rollups:  spec.Rollups,
	}, store)
}

// Select selects the columns of an event from the table.
func (r *Reader[T]) Select() sq.SelectBuilder {
	return postgres.SelectBuilder(r.db, nil, r.spec.Select...)
}

// Create inserts the events, which have ids, in one statement; an event
// whose id and time are stored already is skipped, so inserting a batch
// again is a no-op.
func (r *Reader[T]) Create(ctx context.Context, events ...*T) error {
	if len(events) == 0 {
		return nil
	}

	query, err := postgres.InsertRowsBuilder(r.db, r.spec.Select, events,
		r.spec.Values)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx,
		query.Suffix(r.spec.Hypertable.OnConflictDoNothing()))

	return err
}

// Get the event of id.
func (r *Reader[T]) Get(ctx context.Context, id string) (*T, error) {
	builder := r.Select().Where(sq.Eq{r.spec.IdColumn: id})

	return r.db.Select(ctx, builder, r.spec.ScanOne)
}

// Delete the event of id.
func (r *Reader[T]) Delete(ctx context.Context, id string) error {
	return r.db.Delete(ctx, id)
}

// List the events of filter, the latest first: its page of them. A match
// on a field the table does not have is an eventfilter.ErrUnknownField.
func (r *Reader[T]) List(ctx context.Context,
	filter *eventfilter.Filter) ([]*T, error) {
	builder, err := eventsql.Apply(r.Select(), filter, r.spec.Columns)
	if err != nil {
		return nil, err
	}

	return r.db.CollectRows(ctx, builder, r.spec.Scan)
}

// Histogram counts the events per bucket, resource and key of filter (see
// tshistogram.Histogram.Points): from the views, or, when events is set,
// from the events it selects: its requests and matches, as the resources
// and the time range are those of filter.
func (r *Reader[T]) Histogram(ctx context.Context,
	filter *histogram.Filter,
	events *eventfilter.Filter) ([]*histogram.Point, error) {
	if events == nil {
		return r.histogram.Points(ctx, filter)
	}

	cond, err := eventsql.Cond(events, r.spec.Columns)
	if err != nil {
		return nil, err
	}

	return r.histogram.PointsWhere(ctx, filter, cond)
}

// TopValues implements collectorrepos.TopValuer.
func (r *Reader[T]) TopValues(ctx context.Context,
	filter *eventfilter.Filter, names []string,
	limit uint64) (*collectorrepos.TopValues, error) {
	return r.topValues.TopValues(ctx, filter, names, limit)
}

// ChartCatalog implements chart.Reader.
func (r *Reader[T]) ChartCatalog() chart.Catalog {
	return r.charts.ChartCatalog()
}

// ChartRows implements chart.Reader.
func (r *Reader[T]) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	return r.charts.ChartRows(ctx, req)
}
