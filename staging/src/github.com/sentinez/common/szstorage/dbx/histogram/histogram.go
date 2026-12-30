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

// Package histogram holds the time buckets of the histograms: which ones
// a range is charted in, and the points that fill them. It knows no
// database: the event store (eventhist) reads the points.
package histogram

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// MaxBuckets the most buckets a query returns: a longer range is cut to
// its latest buckets (Window.Truncated).
const MaxBuckets = 1000

// _secondRetention how long the buckets of seconds are kept: they are
// many, and only the latest ones are charted.
const _secondRetention = 7 * 24 * time.Hour

// intervalSpec the buckets of a HistogramInterval: their width, and how
// long they are kept, as long as the events when zero.
type intervalSpec struct {
	bucket    time.Duration
	retention time.Duration
}

// _intervals the buckets of each HistogramInterval. Only the seconds are
// kept shorter than the events.
var _intervals = map[typepb.HistogramInterval]intervalSpec{
	_int10s: {bucket: 10 * time.Second, retention: _secondRetention},
	_int30s: {bucket: 30 * time.Second, retention: _secondRetention},
	_int1m:  {bucket: time.Minute},
	_int5m:  {bucket: 5 * time.Minute},
	_int10m: {bucket: 10 * time.Minute},
	_int15m: {bucket: 15 * time.Minute},
	_int30m: {bucket: 30 * time.Minute},
	_int1h:  {bucket: time.Hour},
	_int3h:  {bucket: 3 * time.Hour},
	_int12h: {bucket: 12 * time.Hour},
}

// Interval is the buckets of a HistogramInterval.
type Interval struct {
	Interval typepb.HistogramInterval
	// Bucket the width of a bucket.
	Bucket time.Duration
	// Retention how long the buckets are kept, as long as the events they
	// count when zero.
	Retention time.Duration
}

// Intervals the buckets of every HistogramInterval, the narrowest first.
func Intervals() []Interval {
	all := make([]Interval, 0, len(_intervals))
	for interval, spec := range _intervals {
		all = append(all, Interval{Interval: interval,
			Bucket: spec.bucket, Retention: spec.retention})
	}
	slices.SortFunc(all, func(a, b Interval) int {
		return cmp.Compare(a.Bucket, b.Bucket)
	})

	return all
}

// The Resolutions and intervals, named by their span: _res<span> and
// _int<span>, s m h d the unit.
const (
	_res5m  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_5_MINUTES
	_res15m = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_15_MINUTES
	_res30m = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_30_MINUTES
	_res1h  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_1_HOUR
	_res3h  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_3_HOURS
	_res6h  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_6_HOURS
	_res12h = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_12_HOURS
	_res24h = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS
	_res2d  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_2_DAYS
	_res7d  = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_7_DAYS
	_res30d = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_30_DAYS

	_intUnspecified = typepb.HistogramInterval_HISTOGRAM_INTERVAL_UNSPECIFIED
	_int10s         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_SECONDS
	_int30s         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_30_SECONDS
	_int1m          = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE
	_int5m          = typepb.HistogramInterval_HISTOGRAM_INTERVAL_5_MINUTES
	_int10m         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_MINUTES
	_int15m         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_15_MINUTES
	_int30m         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_30_MINUTES
	_int1h          = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_HOUR
	_int3h          = typepb.HistogramInterval_HISTOGRAM_INTERVAL_3_HOURS
	_int12h         = typepb.HistogramInterval_HISTOGRAM_INTERVAL_12_HOURS
)

// resolutionSpec the range a Resolution charts and the interval of its
// buckets: as many of them as fill it.
type resolutionSpec struct {
	span     time.Duration
	interval typepb.HistogramInterval
}

// _resolutions the range and default interval of each Resolution.
var _resolutions = map[typepb.HistogramResolution]resolutionSpec{
	_res5m:  {span: 5 * time.Minute, interval: _int10s},
	_res15m: {span: 15 * time.Minute, interval: _int30s},
	_res30m: {span: 30 * time.Minute, interval: _int1m},
	_res1h:  {span: time.Hour, interval: _int1m},
	_res3h:  {span: 3 * time.Hour, interval: _int5m},
	_res6h:  {span: 6 * time.Hour, interval: _int10m},
	_res12h: {span: 12 * time.Hour, interval: _int15m},
	_res24h: {span: 24 * time.Hour, interval: _int30m},
	_res2d:  {span: 2 * 24 * time.Hour, interval: _int1h},
	_res7d:  {span: 7 * 24 * time.Hour, interval: _int3h},
	_res30d: {span: 30 * 24 * time.Hour, interval: _int12h},
}

// _defaultResolution the Resolution of a filter without range.
const _defaultResolution = _res1h

// _ascending the Resolutions, the shortest span first.
var _ascending = slices.SortedFunc(maps.Keys(_resolutions),
	func(a, b typepb.HistogramResolution) int {
		return cmp.Compare(_resolutions[a].span, _resolutions[b].span)
	})

// Point the number of events of a resource and key, or value, in the
// bucket starting at Time.
type Point struct {
	Time       time.Time
	ResourceId string
	// Key what the histogram splits the events by, besides the resource,
	// ex: the http status; 0 when by nothing.
	Key int32
	// Value the value counted by a histogram of values, else empty.
	Value string
	Total int64
}

// Filter selects the points of a histogram, oldest first; a zero field
// does not filter.
type Filter struct {
	// Resolution picked by the range when zero (Filter.resolution).
	Resolution  typepb.HistogramResolution
	ResourceIds []string
	TenantIds   []string
	// From and To the range of the buckets, and the one picking the
	// Resolution when zero. The buckets start before To (exclusive), else
	// end with the current one, and start at From rounded down to a
	// bucket, else a span of the Resolution before the end: at most
	// MaxBuckets of them, the latest ones.
	From time.Time
	To   time.Time
}

// Window the buckets a Filter reads (see WindowOf).
type Window struct {
	// Interval the width of a bucket.
	Interval typepb.HistogramInterval
	// From the start of the first bucket, To the end of the last one.
	From time.Time
	To   time.Time
	// Truncated the range held more than MaxBuckets buckets: From was
	// moved later, so the latest ones are read.
	Truncated bool
}

// series the points of a resource and key.
type series struct {
	resourceId string
	key        int32
}

// WindowOf the buckets filter, nil included, reads at now; an unknown
// Resolution is an error.
func WindowOf(filter *Filter, now time.Time) (Window, error) {
	res := filter.resolution(now)
	spec, ok := _resolutions[res]
	if !ok {
		return Window{}, fmt.Errorf("histogram: unknown resolution %d", res)
	}

	return filter.window(spec, now), nil
}

// Resolve sets f.Resolution to the one the points of f use at now, f.From
// and f.To to the bounds of its buckets, so the points of f read the very
// Window returned; an unknown Resolution has a zero Window.
func (f *Filter) Resolve(now time.Time) Window {
	f.Resolution = f.resolution(now)

	w, err := WindowOf(f, now)
	if err != nil {
		return Window{}
	}
	f.From, f.To = w.From, w.To

	return w
}

// resolution the Resolution of f, nil included: the one set, else the
// shortest that fits the range From to To (resolutionSpec.fits), else the
// longest; _defaultResolution without a range.
func (f *Filter) resolution(now time.Time) typepb.HistogramResolution {
	switch {
	case f == nil:
		return _defaultResolution
	case f.Resolution != 0:
		return f.Resolution
	case f.From.IsZero():
		return _defaultResolution
	}

	to := f.To
	if to.IsZero() {
		to = now
	}

	span := to.Sub(f.From)
	if span <= 0 {
		return _defaultResolution
	}

	age := now.Sub(f.From)
	for _, res := range _ascending {
		if _resolutions[res].fits(span, age) {
			return res
		}
	}

	return _ascending[len(_ascending)-1]
}

// fits whether s charts a range of span starting age ago: its view still
// keeps that start, and its span holds the range but one bucket, so a
// range a little longer, e.g. from the midnight 7 days ago, keeps its
// Resolution instead of the next, much longer one.
func (s resolutionSpec) fits(span, age time.Duration) bool {
	view := _intervals[s.interval]
	if view.retention != 0 && age > view.retention {
		return false
	}

	return s.span+view.bucket >= span
}

// window the buckets of spec f reads, nil included: those starting before
// To when set, else up to the current one, that of now; from From when
// set, else a span of spec before; at most MaxBuckets, the latest ones.
func (f *Filter) window(spec resolutionSpec, now time.Time) Window {
	bucket := _intervals[spec.interval].bucket
	// the end of the current bucket, else To: the buckets start before it
	end := now.Truncate(bucket).Add(bucket)
	if f != nil && !f.To.IsZero() {
		end = ceil(f.To, bucket)
	}

	start := end.Add(-spec.span)
	if f != nil && !f.From.IsZero() && f.From.Before(end) {
		start = f.From.Truncate(bucket)
	}

	return Window{
		Interval: spec.interval,
		From:     start.UTC(),
		To:       end.UTC(),
	}.capped()
}

// capped w, or its latest MaxBuckets buckets when it has more.
func (w Window) capped() Window {
	if w.Count() <= MaxBuckets {
		return w
	}

	w.From = w.To.Add(-MaxBuckets * w.Bucket())
	w.Truncated = true

	return w
}

// ErrNotRefinement an interval whose buckets do not split those of a
// Window in whole ones.
var ErrNotRefinement = errors.New("histogram: interval does not split " +
	"the buckets")

// Refined w in the narrower buckets of interval, over the same range, w
// itself when interval is unspecified: those of w must be made of whole
// ones (ErrNotRefinement); at most MaxBuckets, the latest ones.
func (w Window) Refined(interval typepb.HistogramInterval) (Window, error) {
	if interval == _intUnspecified || interval == w.Interval {
		return w, nil
	}

	spec, ok := _intervals[interval]
	if !ok || w.Bucket()%spec.bucket != 0 {
		return Window{}, fmt.Errorf("%w: %s of %s", ErrNotRefinement,
			interval, w.Interval)
	}
	w.Interval = interval

	return w.capped(), nil
}

// Bucket the width of a bucket, 0 for the zero Window.
func (w Window) Bucket() time.Duration {
	return _intervals[w.Interval].bucket
}

// Retention how long the buckets are kept, as long as the events they count
// when 0.
func (w Window) Retention() time.Duration {
	return _intervals[w.Interval].retention
}

// Count the number of buckets, 0 for the zero Window.
func (w Window) Count() int {
	bucket := w.Bucket()
	if bucket == 0 {
		return 0
	}

	return int(w.To.Sub(w.From) / bucket)
}

// Resources the resources of f, nil included.
func (f *Filter) Resources() []string {
	if f == nil {
		return nil
	}

	return f.ResourceIds
}

// Fill the points of w, oldest first then per resource and key: those of
// points, a zero one for each bucket of a series without; the series
// those of points and resourceIds, the latter with key 0 when without.
func (w Window) Fill(points []*Point, resourceIds []string) []*Point {
	type slot struct {
		series
		millis int64
	}

	found := make(map[slot]*Point, len(points))
	for _, p := range points {
		s := series{resourceId: p.ResourceId, key: p.Key}
		found[slot{series: s, millis: p.Time.UnixMilli()}] = p
	}

	all := seriesOf(points, resourceIds)
	count, bucket := w.Count(), w.Bucket()
	filled := make([]*Point, 0, count*len(all))
	for i := range count {
		start := w.From.Add(time.Duration(i) * bucket)
		for _, s := range all {
			p, ok := found[slot{series: s, millis: start.UnixMilli()}]
			if !ok {
				p = &Point{Time: start, ResourceId: s.resourceId, Key: s.key}
			}
			filled = append(filled, p)
		}
	}

	return filled
}

// Counted the points of events: all but the zero ones, which Fill adds back.
// It reuses points.
func Counted(points []*Point) []*Point {
	return slices.DeleteFunc(points, func(p *Point) bool {
		return p.Total == 0
	})
}

// seriesOf the series of points, then those of resourceIds without any
// point, with key 0; sorted by resource then key.
func seriesOf(points []*Point, resourceIds []string) []series {
	all := make([]series, 0, len(points)+len(resourceIds))
	counted := make(map[string]bool, len(resourceIds))
	for _, p := range points {
		counted[p.ResourceId] = true
		all = append(all, series{resourceId: p.ResourceId, key: p.Key})
	}
	for _, id := range resourceIds {
		if !counted[id] {
			all = append(all, series{resourceId: id})
		}
	}

	slices.SortFunc(all, func(a, b series) int {
		return cmp.Or(cmp.Compare(a.resourceId, b.resourceId),
			cmp.Compare(a.key, b.key))
	})

	return slices.Compact(all)
}

// ceil the first multiple of d from t on.
func ceil(t time.Time, d time.Duration) time.Time {
	truncated := t.Truncate(d)
	if truncated.Before(t) {
		return truncated.Add(d)
	}

	return truncated
}
