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

// Package histogram counts the events of an event hypertable per time
// bucket, resource and key, in a continuous aggregate per interval:
// the series of the charts of the events.
package histogram

import (
	"context"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// errTimeColumn the time column of the source of a Histogram, counted by
// PointsWhere, does not hold unix milliseconds.
var errTimeColumn = errors.New(
	"histogram: source time column must hold unix milliseconds")

// Spec describes the histograms of an event hypertable.
type Spec struct {
	Source timescale.Hypertable
	// Key an INTEGER column of Source the points are split by, besides
	// the resource, ex: the http status; none when empty.
	Key string
}

// Histogram the continuous aggregates of a Spec, and its source.
type Histogram struct {
	views *Views
	key   string
	// source the hypertable PointsWhere counts the events of, normalized,
	// and db its rows.
	source timescale.Hypertable
	db     dbx.Database[histogram.Point]
}

// New returns the Histogram of spec, its views, named after the source
// table and their interval (<source>.1m), synced on the way; its
// source hypertable must exist.
func New(ctx context.Context, conf *settingpb.Config,
	spec Spec) (*Histogram, error) {

	source, err := spec.Source.Normalized()
	if err != nil {
		return nil, err
	}
	if !source.MillisTime() {
		return nil, errTimeColumn
	}

	views, err := NewViews(ctx, conf, spec.def(), histogram.Intervals())
	if err != nil {
		return nil, err
	}

	db, err := postgres.Open[histogram.Point](ctx, conf, source.Schema,
		postgres.NoSync)
	if err != nil {
		return nil, err
	}

	return &Histogram{views: views, key: spec.Key, source: source, db: db}, nil
}

// Points the points of filter, nil included, oldest first: one per
// bucket, resource and key, 0 when the bucket has no event, a resource of
// the filter without any counted with key 0.
func (h *Histogram) Points(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {

	view, w, err := h.views.of(filter, time.Now())
	if err != nil {
		return nil, err
	}

	points, err := view.CollectRows(ctx,
		pointsQuery(view.Table(), h.key, filter, w), scanKey)
	if err != nil {
		return nil, err
	}

	return w.Fill(points, filter.Resources()), nil
}

// Views the continuous aggregates of h.
func (h *Histogram) Views() *Views {
	return h.views
}

// Key the column the points are split by, none when empty.
func (h *Histogram) Key() string {
	return h.key
}

// PointsWhere the points of filter, nil included, as Points, but of the
// events of the source hypertable that where selects, none when nil: they
// are counted on the fly, not read from a view.
func (h *Histogram) PointsWhere(ctx context.Context,
	filter *histogram.Filter,
	where sq.Sqlizer) ([]*histogram.Point, error) {

	w, err := histogram.WindowOf(filter, time.Now())
	if err != nil {
		return nil, err
	}

	b := bucketQuery(h.sourceOf(w), h.key, "count(*)", filter, w)
	if where != nil {
		b = b.Where(where)
	}

	points, err := h.db.CollectRows(ctx, b, scanKey)
	if err != nil {
		return nil, err
	}

	return w.Fill(points, filter.Resources()), nil
}

// sourceOf the source hypertable as bucketQuery reads it: the events
// bucketed on the fly, by their time.
func (h *Histogram) sourceOf(w histogram.Window) bucketSource {
	return bucketSource{
		table:  h.db.Table(),
		bucket: h.source.TimeBucket(w.Bucket()),
		time:   h.source.TimeColumn,
	}
}

// def the views of s.
func (s Spec) def() ViewDef {
	def := ViewDef{Source: s.Source}
	if s.Key != "" {
		def.GroupBy = []string{s.Key}
	}

	return def
}

// pointsQuery sums the totals of the view per bucket, resource and key:
// over the tenants, one per resource, of the filter and w.
func pointsQuery(view dbx.Table, key string, filter *histogram.Filter,
	w histogram.Window) sq.SelectBuilder {

	return bucketQuery(viewSource(view), key, _sumTotal, filter, w)
}

// bucketSource where a bucketQuery reads: a table, the SQL of the start of
// the bucket of its rows, and the column bounding them.
type bucketSource struct {
	table  dbx.Table
	bucket string
	time   string
}

// viewSource the source of a view: its buckets are stored.
func viewSource(view dbx.Table) bucketSource {
	return bucketSource{
		table:  view,
		bucket: timescale.BucketColumn,
		time:   timescale.BucketColumn,
	}
}

// bucketQuery selects total per bucket, resource and column of src, of the
// filter and w, oldest first; the column is 0 when empty.
func bucketQuery(src bucketSource, column, total string,
	filter *histogram.Filter, w histogram.Window) sq.SelectBuilder {

	selected := "0"
	groupBy := []string{src.bucket, typepb.Owner_ResourceId}
	if column != "" {
		selected = column
		groupBy = append(groupBy, column)
	}

	b := sq.Select(src.bucket, typepb.Owner_ResourceId, selected, total).
		From(src.table.String()).
		Where(sq.GtOrEq{src.time: w.From.UnixMilli()}).
		Where(sq.Lt{src.time: w.To.UnixMilli()}).
		GroupBy(groupBy...).
		OrderBy(src.bucket, typepb.Owner_ResourceId)

	return scoped(b, filter)
}

// scoped b with the resource and tenant conditions of f, nil included.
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

// scanKey scans the rows of a bucketQuery of an INTEGER column, or of
// none, into Point.Key.
func scanKey(rows dbx.Rows) ([]*histogram.Point, error) {
	return scanPoints(rows, func(p *histogram.Point) any { return &p.Key })
}

// scanValue scans the rows of a bucketQuery of a TEXT column into
// Point.Value.
func scanValue(rows dbx.Rows) ([]*histogram.Point, error) {
	return scanPoints(rows, func(p *histogram.Point) any { return &p.Value })
}

// scanPoints scans the rows of a bucketQuery, its column into the field
// of the histogram.Point that column returns.
func scanPoints(rows dbx.Rows,
	column func(*histogram.Point) any) ([]*histogram.Point, error) {
	var points []*histogram.Point
	for rows.Next() {
		var (
			point  histogram.Point
			millis int64
		)

		err := rows.Scan(&millis, &point.ResourceId, column(&point),
			&point.Total)
		if err != nil {
			return nil, err
		}

		point.Time = time.UnixMilli(millis).UTC()
		points = append(points, &point)
	}

	return points, rows.Err()
}
