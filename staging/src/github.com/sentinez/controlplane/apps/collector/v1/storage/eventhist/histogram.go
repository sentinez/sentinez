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

// Package eventhist counts the events of a table per time bucket, resource
// and key, from the views of its Source: the series of the histograms of the
// events, and the values of a column.
package eventhist

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Histogram the views of the events counted per bucket, resource and key,
// and their source.
type Histogram struct {
	src     es.Source
	dialect es.Dialect
	views   es.Views
	key     string
}

// Open returns the Histogram of the events of src, its views, one per
// interval, synced on the way. Key an INTEGER column of the events the
// points are split by, besides the resource, ex: the http status; none when
// empty.
func Open(ctx context.Context, src es.Source, d es.Dialect,
	key string) (*Histogram, error) {
	var def es.ViewDef
	if key != "" {
		def.GroupBy = []string{key}
	}

	views, err := src.OpenViews(ctx, def, histogram.Intervals())
	if err != nil {
		return nil, err
	}

	return &Histogram{src: src, dialect: d, views: views, key: key}, nil
}

// Views the views of h.
func (h *Histogram) Views() es.Views {
	return h.views
}

// Points the points of filter, nil included, oldest first: one per
// bucket, resource and key, 0 when the bucket has no event, a resource of
// the filter without any counted with key 0.
func (h *Histogram) Points(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	view, w, err := viewOf(h.views, filter, time.Now())
	if err != nil {
		return nil, err
	}

	return filled(ctx, h.src,
		bucketQuery(view, h.dialect, h.key, filter, w), filter, w)
}

// PointsWhere the points of filter, nil included, as Points, but of the
// events that where selects, none when nil: they are counted on the fly, not
// read from a view.
func (h *Histogram) PointsWhere(ctx context.Context,
	filter *histogram.Filter, where sq.Sqlizer) ([]*histogram.Point, error) {
	w, err := histogram.WindowOf(filter, time.Now())
	if err != nil {
		return nil, err
	}

	b := bucketQuery(h.src.Table(), h.dialect, h.key, filter, w)
	if where != nil {
		b = b.Where(where)
	}

	return filled(ctx, h.src, b, filter, w)
}

// filled the points of b, a query of the filter and w, and those of 0 of
// the buckets without events.
func filled(ctx context.Context, src es.Source, b sq.SelectBuilder,
	filter *histogram.Filter, w histogram.Window) ([]*histogram.Point, error) {
	points, err := es.Collect(ctx, src, b, scanKey)
	if err != nil {
		return nil, err
	}

	return w.Fill(points, filter.Resources()), nil
}

// viewOf the view and window of the resolution of filter, nil included.
func viewOf(views es.Views, filter *histogram.Filter,
	now time.Time) (es.Table, histogram.Window, error) {
	w, err := histogram.WindowOf(filter, now)
	if err != nil {
		return es.Table{}, histogram.Window{}, err
	}

	view, ok := views.At(w)
	if !ok {
		return es.Table{}, w, fmt.Errorf(
			"histogram: no view of interval %d", w.Interval)
	}

	return view, w, nil
}

// bucketQuery selects the total per bucket, resource and column of t, of the
// filter and w, oldest first; the column is 0 when empty. The rows of a view
// are summed, those of the events counted, bucketed on the fly.
func bucketQuery(t es.Table, d es.Dialect, column string,
	filter *histogram.Filter, w histogram.Window) sq.SelectBuilder {
	return groupedQuery(t, d, column, t.Read(es.Total), filter, w)
}

// groupedQuery is bucketQuery of the SQL total of a group of rows.
func groupedQuery(t es.Table, d es.Dialect, column, total string,
	filter *histogram.Filter, w histogram.Window) sq.SelectBuilder {
	bucket := t.TimeColumn
	if !t.Rolled {
		bucket = d.Bucket(w.Bucket(), t.TimeColumn)
	}

	selected := "0"
	groupBy := []string{bucket, typepb.Owner_ResourceId}
	if column != "" {
		selected = column
		groupBy = append(groupBy, column)
	}

	b := sq.Select(bucket, typepb.Owner_ResourceId, selected, total)

	return within(b, t, filter, w).
		GroupBy(groupBy...).
		OrderBy(bucket, typepb.Owner_ResourceId)
}

// within b over the rows of t in the buckets of w, of the filter.
func within(b sq.SelectBuilder, t es.Table, filter *histogram.Filter,
	w histogram.Window) sq.SelectBuilder {
	return scoped(b.From(t.Name.String()).
		Where(sq.GtOrEq{t.TimeColumn: w.From.UnixMilli()}).
		Where(sq.Lt{t.TimeColumn: w.To.UnixMilli()}), filter)
}

func scoped(b sq.SelectBuilder, f *histogram.Filter) sq.SelectBuilder {
	if f == nil {
		return b
	}

	if len(f.ResourceIds) > 0 {
		b = b.Where(sq.Eq{typepb.Owner_ResourceId: f.ResourceIds})
	}
	if len(f.TenantIds) > 0 {
		b = b.Where(sq.Eq{typepb.Owner_TenantId: f.TenantIds})
	}

	return b
}

func scanKey(rows dbx.Rows) ([]*histogram.Point, error) {
	return scanPoints(rows, func(p *histogram.Point) any { return &p.Key })
}

func scanValue(rows dbx.Rows) ([]*histogram.Point, error) {
	return scanPoints(rows, func(p *histogram.Point) any { return &p.Value })
}

func scanPoints(rows dbx.Rows,
	column func(*histogram.Point) any) ([]*histogram.Point, error) {
	return es.ScanEach(rows, func(p *histogram.Point) error {
		var millis int64
		err := rows.Scan(&millis, &p.ResourceId, column(p), &p.Total)
		p.Time = time.UnixMilli(millis).UTC()

		return err
	})
}
