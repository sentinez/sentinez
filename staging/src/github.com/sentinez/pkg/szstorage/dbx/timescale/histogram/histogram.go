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
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

const _totalColumn = "total"

// errTimeColumn the time column of the source of a Histogram, counted by
// PointsWhere, does not hold unix milliseconds.
var errTimeColumn = errors.New(
	"histogram: source time column must hold unix milliseconds")

// _sumTotal the events of the rows of a group of a view.
const _sumTotal = "sum(" + _totalColumn + ")::BIGINT"

// _lateEvents how late the events of Kafka are still counted by the views
// of seconds and minutes, e.g. the backlog of a collector restart.
const _lateEvents = 2 * time.Hour

// viewSpec the continuous aggregate of the buckets of a HistogramInterval:
// its name suffix, bucket, how late its events are still counted and how
// often, and its retention, that of the source when zero.
type viewSpec struct {
	suffix    string
	bucket    time.Duration
	late      time.Duration
	schedule  time.Duration
	retention time.Duration
}

// newViewSpec the view of the buckets of interval, refreshed as often as
// they fill, 10 seconds to 30 minutes; the latest ones, not materialized yet,
// are aggregated on query (RealTime). The events of a Kafka backlog are
// counted up to _lateEvents late, 3 days for the buckets of hours; not
// more: TimescaleDB invalidates the whole time range of a transaction, so
// a batch holding one old event would make every refresh recompute it all.
func newViewSpec(interval histogram.Interval) viewSpec {
	bucket := interval.Bucket
	spec := viewSpec{
		suffix:    suffixOf(bucket),
		bucket:    bucket,
		late:      _lateEvents,
		schedule:  min(max(bucket, 10*time.Second), 30*time.Minute),
		retention: interval.Retention,
	}

	if bucket >= time.Hour {
		spec.late = 3 * 24 * time.Hour
	}

	return spec
}

// refresh the refresh policy of s: the buckets completed up to a minute
// ago (or a bucket, when shorter) are materialized, so the queries
// aggregate few raw events.
func (s viewSpec) refresh() timescale.RefreshPolicy {
	return timescale.RefreshPolicy{
		StartOffset: s.late,
		EndOffset:   min(s.bucket, time.Minute),
		Schedule:    s.schedule,
	}
}

// _views the view of each HistogramInterval, named by its bucket: the
// Resolutions of one interval share it.
var _views = newViewSpecs()

func newViewSpecs() map[typepb.HistogramInterval]viewSpec {
	specs := map[typepb.HistogramInterval]viewSpec{}
	for _, interval := range histogram.Intervals() {
		specs[interval.Interval] = newViewSpec(interval)
	}

	return specs
}

// suffixOf names the view of buckets of bucket: 10s, 1m, 3h. The views
// are created under it: a name must not change.
func suffixOf(bucket time.Duration) string {
	switch {
	case bucket < time.Minute:
		return strconv.Itoa(int(bucket.Seconds())) + "s"
	case bucket < time.Hour:
		return strconv.Itoa(int(bucket.Minutes())) + "m"
	default:
		return strconv.Itoa(int(bucket.Hours())) + "h"
	}
}

// Spec describes the histograms of an event hypertable.
type Spec struct {
	Source timescale.Hypertable
	// Key an INTEGER column of Source the points are split by, besides
	// the resource, ex: the http status; none when empty.
	Key string
}

// Histogram the continuous aggregates of a Spec, and its source.
type Histogram struct {
	views views
	key   string
	// source the hypertable PointsWhere counts the events of, normalized,
	// and db its rows.
	source timescale.Hypertable
	db     dbx.Database[histogram.Point]
}

// views the continuous aggregates of a histogram, one per interval.
type views map[typepb.HistogramInterval]*timescale.View[histogram.Point]

// viewDef the views of a histogram, but their resolution: the events
// counted per bucket, resource, tenant then groupBy.
type viewDef struct {
	source timescale.Hypertable
	// name inserted in the view names, <source>.<name>.1m: the
	// views of one source with another groupBy need one.
	name    string
	groupBy []string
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

	views, err := newViews(ctx, conf, spec.def())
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

// Totals the events of resourceIds, all of them without any, per bucket of w
// then key, over the resources: without the buckets of no event. The key is
// that of the Spec, 0 when split is false.
func (h *Histogram) Totals(ctx context.Context, w histogram.Window,
	resourceIds []string, split bool) ([]*histogram.Point, error) {
	view, err := h.views.at(w)
	if err != nil {
		return nil, err
	}

	key := ""
	if split {
		key = h.key
	}

	return view.CollectRows(ctx,
		totalsQuery(view.Table(), key, resourceIds, w), scanKey)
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
func (s Spec) def() viewDef {
	def := viewDef{source: s.Source}
	if s.Key != "" {
		def.groupBy = []string{s.Key}
	}

	return def
}

// newViews creates, or syncs, the views of def, one per interval.
func newViews(ctx context.Context, conf *settingpb.Config,
	def viewDef) (views, error) {

	v := make(views, len(_views))
	for interval := range _views {
		view, err := timescale.NewView[histogram.Point](ctx, conf,
			def.schema(interval))
		if err != nil {
			return nil, err
		}
		v[interval] = view
	}

	return v, nil
}

// of the view and window of the resolution of filter, nil included.
func (v views) of(filter *histogram.Filter,
	now time.Time) (*timescale.View[histogram.Point], histogram.Window,
	error) {

	w, err := histogram.WindowOf(filter, now)
	if err != nil {
		return nil, histogram.Window{}, err
	}

	view, err := v.at(w)

	return view, w, err
}

// at the view of the buckets of w.
func (v views) at(
	w histogram.Window) (*timescale.View[histogram.Point], error) {
	view, ok := v[w.Interval]
	if !ok {
		return nil, fmt.Errorf(
			"histogram: no view of interval %d", w.Interval)
	}

	return view, nil
}

// schema the view of d at interval: the events counted per bucket,
// resource, tenant then groupBy, kept for the retention of the view, else
// that of the source, so the buckets live as long as the events they count.
func (d viewDef) schema(interval typepb.HistogramInterval,
) timescale.ViewSchema {
	spec := _views[interval]
	groupBy := append([]string{typepb.Owner_ResourceId,
		typepb.Owner_TenantId}, d.groupBy...)

	name := d.source.Schema.Table.String() + "."
	if d.name != "" {
		name += d.name + "."
	}

	return timescale.ViewSchema{
		Name:       dbx.Table(name + spec.suffix),
		Source:     d.source,
		Bucket:     spec.bucket,
		GroupBy:    groupBy,
		Aggregates: []timescale.Aggregate{{Expr: "count(*)", As: _totalColumn}},
		RealTime:   true,
		Refresh:    spec.refresh(),
		Retention:  cmp.Or(spec.retention, d.source.Retention),
	}
}

// pointsQuery sums the totals of the view per bucket, resource and key:
// over the tenants, one per resource, of the filter and w.
func pointsQuery(view dbx.Table, key string, filter *histogram.Filter,
	w histogram.Window) sq.SelectBuilder {

	return bucketQuery(viewSource(view), key, _sumTotal, filter, w)
}

// totalsQuery sums the totals of the view per bucket and key, 0 when empty:
// over the tenants and resources.
func totalsQuery(view dbx.Table, key string, resourceIds []string,
	w histogram.Window) sq.SelectBuilder {
	src := viewSource(view)
	selected := "0"
	groupBy := []string{src.bucket}
	if key != "" {
		selected = key
		groupBy = append(groupBy, key)
	}

	b := sq.Select(src.bucket, "''", selected, _sumTotal).
		From(src.table.String()).
		Where(sq.GtOrEq{src.time: w.From.UnixMilli()}).
		Where(sq.Lt{src.time: w.To.UnixMilli()}).
		GroupBy(groupBy...)

	return scoped(b, &histogram.Filter{ResourceIds: resourceIds})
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
