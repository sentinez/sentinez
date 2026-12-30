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

// Package eventreader reads an event table: the list of its events,
// their histogram and their top values, bound once to the table, its
// columns and its filters.
package eventreader

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventhist"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/topvalues"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
)

var (
	_ collectorrepos.TopValuer = (*Reader[struct{}])(nil)
	_ chart.Reader             = (*Reader[struct{}])(nil)
)

// Spec describes the events of a kind: their table, the columns the filters
// and charts read, and how a row becomes an event.
type Spec[T any] struct {
	Table dbx.TimeSeries
	// Key an INTEGER column of the table the histogram splits the
	// counts by, besides the resource, ex: the http status; none when
	// empty.
	Key string
	// Counted a TEXT column of the table whose values are counted (see
	// Reader.Counted), ex: the client ip; none when empty. Its views have
	// up to a row per event.
	Counted string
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

// Reader the events of a kind, over an engine of event storage; the filters,
// histogram, top values and charts of its Spec.
type Reader[T any] struct {
	spec      Spec[T]
	src       es.Source
	histogram *eventhist.Histogram
	counted   *eventhist.Values
	topValues *topvalues.Reader
	charts    *chartquery.Reader
}

// New returns the Reader of spec on engine, its table and views synced on
// the way.
func New[T any](ctx context.Context, engine es.Engine,
	spec Spec[T]) (*Reader[T], error) {
	src, err := engine.Open(ctx, spec.Table)
	if err != nil {
		return nil, err
	}

	d := engine.Dialect()
	spec.Columns.Dialect = d

	hist, err := eventhist.Open(ctx, src, d, spec.Key)
	if err != nil {
		return nil, err
	}

	r := &Reader[T]{spec: spec, src: src, histogram: hist,
		topValues: topvalues.Open(src, spec.Columns)}
	if spec.Counted != "" {
		r.counted, err = eventhist.OpenValues(ctx, src, d, spec.Counted)
		if err != nil {
			return nil, err
		}
	}

	r.charts, err = chartquery.Open(ctx, r.chartSpec(), src)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// chartSpec the charts of the events, read from the views of r too.
func (r *Reader[T]) chartSpec() chartquery.Spec {
	spec := chartquery.Spec{
		Columns:   r.spec.Columns,
		Measures:  r.spec.Measures,
		Key:       r.spec.Key,
		Histogram: r.histogram.Views(),
		Rollups:   r.spec.Rollups,
	}
	if r.counted != nil {
		spec.Counts = []chartquery.Counts{{
			Fields: []string{r.spec.Counted}, Views: r.counted.Views()}}
	}

	return spec
}

// Counted the values of the Counted column of the Spec, nil without one.
func (r *Reader[T]) Counted() *eventhist.Values {
	return r.counted
}

// Source the events the Reader reads, for the queries of a kind of its own.
func (r *Reader[T]) Source() es.Source {
	return r.src
}

// Dialect the SQL of the engine of the events.
func (r *Reader[T]) Dialect() es.Dialect {
	return r.spec.Columns.Dialect
}

// Columns those the filters apply to, in the Dialect of the engine.
func (r *Reader[T]) Columns() eventsql.Columns {
	return r.spec.Columns
}

// Select selects the columns of an event from the table.
func (r *Reader[T]) Select() sq.SelectBuilder {
	return sq.Select(r.spec.Select...).From(r.src.Table().Name.String())
}

// Create inserts the events, which have ids, in one statement; an event
// whose id and time are stored already is skipped, so inserting a batch
// again is a no-op.
func (r *Reader[T]) Create(ctx context.Context, events ...*T) error {
	if len(events) == 0 {
		return nil
	}

	rows := make([][]any, 0, len(events))
	for _, event := range events {
		values, err := r.spec.Values(event)
		if err != nil {
			return err
		}
		rows = append(rows, values)
	}

	return r.src.Insert(ctx, r.spec.Select, rows)
}

// Get the event of id.
func (r *Reader[T]) Get(ctx context.Context, id string) (*T, error) {
	builder := r.Select().Where(sq.Eq{r.spec.IdColumn: id})

	return es.One(ctx, r.src, builder, r.spec.ScanOne)
}

// Delete the event of id.
func (r *Reader[T]) Delete(ctx context.Context, id string) error {
	return r.src.Delete(ctx, id)
}

// List the events of filter, the latest first: its page of them. A match
// on a field the table does not have is an eventfilter.ErrUnknownField.
func (r *Reader[T]) List(ctx context.Context,
	filter *eventfilter.Filter) ([]*T, error) {
	builder, err := eventsql.Apply(r.Select(), filter, r.spec.Columns)
	if err != nil {
		return nil, err
	}

	return es.Collect(ctx, r.src, builder, r.spec.Scan)
}

// Histogram counts the events per bucket, resource and key of filter (see
// eventhist.Histogram.Points): from the views, or, when events is set,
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

func (r *Reader[T]) TopValues(ctx context.Context,
	filter *eventfilter.Filter, names []string,
	limit uint64) (*collectorrepos.TopValues, error) {
	return r.topValues.TopValues(ctx, filter, names, limit)
}

// ChartCatalog implements chart.Reader.
func (r *Reader[T]) ChartCatalog() chart.Catalog {
	return r.charts.ChartCatalog()
}

// ChartKeys implements chart.Reader.
func (r *Reader[T]) ChartKeys(ctx context.Context,
	req *chart.Request) ([]string, error) {
	return r.charts.ChartKeys(ctx, req)
}

// ChartRows implements chart.Reader.
func (r *Reader[T]) ChartRows(ctx context.Context,
	req *chart.Request) (*chart.Rows, error) {
	return r.charts.ChartRows(ctx, req)
}
