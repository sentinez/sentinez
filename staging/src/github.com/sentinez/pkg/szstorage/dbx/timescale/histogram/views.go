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

package histogram

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Total the number of events of a row of a view.
var Total = timescale.Aggregate{
	Fn: timescale.Count, Expr: "*", As: "total"}

// _sumTotal the events of the rows of a group of a view.
var _sumTotal = Total.MergedSQL()

// How late the events of Kafka are still counted, e.g. the backlog of a
// collector restart: by the views of buckets shorter than _baseBucket, and by
// the others.
const (
	_lateEvents     = 2 * time.Hour
	_baseLateEvents = 3 * 24 * time.Hour
)

// _baseBucket the buckets of the base view of the events: the views of wider
// ones are made of it, so what they have not materialized yet, up to their
// current bucket, aggregates few rows instead of hours of events.
const _baseBucket = 5 * time.Minute

// _baseLag how long after their end the buckets of the base view are
// materialized at the latest: the views made of it wait for them.
const _baseLag = 3 * _baseBucket

// ViewDef the views of an event hypertable, but their buckets: the Total and
// Aggregates of the events per bucket, resource, tenant then GroupBy.
type ViewDef struct {
	Source timescale.Hypertable
	// Name inserted in the view names, <source>.<name>.1m: the
	// views of one source with another GroupBy need one.
	Name       string
	GroupBy    []string
	Aggregates []timescale.Aggregate
}

// Views the continuous aggregates of a ViewDef, one per interval.
type Views struct {
	// intervals those of the views, the widest first.
	intervals []histogram.Interval
	views     views
}

// views the view of each interval.
type views map[typepb.HistogramInterval]*timescale.View[histogram.Point]

// NewViews creates, or syncs, the views of def, one per interval; intervals
// are the narrowest first, so the base one is created before those made of
// it, which need it among them.
func NewViews(ctx context.Context, conf *settingpb.Config, def ViewDef,
	intervals []histogram.Interval) (*Views, error) {
	v := &Views{views: make(views, len(intervals))}
	for _, i := range intervals {
		view, err := timescale.NewView[histogram.Point](ctx, conf,
			def.schema(i))
		if err != nil {
			return nil, err
		}
		v.views[i.Interval] = view
		v.intervals = append(v.intervals, i)
	}
	slices.Reverse(v.intervals)

	return v, nil
}

// Best the view of the widest buckets making those of w, whose rows are kept
// at now: the fewest rows to read. False when no view holds them.
func (v *Views) Best(w histogram.Window, now time.Time) (dbx.Table, bool) {
	for _, i := range v.intervals {
		if holds(i, w, now) {
			return v.views[i.Interval].Table(), true
		}
	}

	return "", false
}

// holds whether the buckets of i make those of w, and are kept at now.
func holds(i histogram.Interval, w histogram.Window, now time.Time) bool {
	if w.Bucket() == 0 || w.Bucket()%i.Bucket != 0 {
		return false
	}

	return i.Retention == 0 || !w.From.Before(now.Add(-i.Retention))
}

// of the view and window of the resolution of filter, nil included.
func (v *Views) of(filter *histogram.Filter,
	now time.Time) (*timescale.View[histogram.Point], histogram.Window,
	error) {

	w, err := histogram.WindowOf(filter, now)
	if err != nil {
		return nil, histogram.Window{}, err
	}

	view, ok := v.views[w.Interval]
	if !ok {
		return nil, w, fmt.Errorf(
			"histogram: no view of interval %d", w.Interval)
	}

	return view, w, nil
}

// schema the view of d at i, kept for the retention of i, else that of the
// source, so the buckets live as long as the events they count.
func (d ViewDef) schema(i histogram.Interval) timescale.ViewSchema {
	owner := []string{typepb.Owner_ResourceId, typepb.Owner_TenantId}
	sch := timescale.ViewSchema{
		Name:    d.viewName(i.Bucket),
		Source:  d.Source,
		Bucket:  i.Bucket,
		GroupBy: slices.Concat(owner, d.GroupBy),
		Aggregates: slices.Concat(
			[]timescale.Aggregate{Total}, d.Aggregates),
		Indexes:   owner,
		RealTime:  true,
		Refresh:   refreshOf(i.Bucket),
		Retention: cmp.Or(i.Retention, d.Source.Retention),
	}
	if derived(i.Bucket) {
		sch.Parent = d.viewName(_baseBucket)
	}

	return sch
}

// viewName the name of the view of d of buckets of bucket.
func (d ViewDef) viewName(bucket time.Duration) dbx.Table {
	name := d.Source.Schema.Table.String() + "."
	if d.Name != "" {
		name += d.Name + "."
	}

	return dbx.Table(name + suffixOf(bucket))
}

// derived whether the view of buckets of bucket is made of the base one.
func derived(bucket time.Duration) bool {
	return bucket > _baseBucket
}

// refreshOf the refresh policy of the view of buckets of bucket, refreshed as
// often as they fill, 10 seconds to 30 minutes; the latest ones, not
// materialized yet, are aggregated on query (RealTime): those completed up to
// a minute ago (or a bucket, when shorter) are, or, for a derived view, once
// the base one holds them.
//
// TimescaleDB invalidates the whole time range of a transaction: a batch
// holding one old event makes the refreshes recompute all of it, up to the
// StartOffset. The base view goes as far back as the ones made of it, which
// only see the events it counted.
func refreshOf(bucket time.Duration) timescale.RefreshPolicy {
	policy := timescale.RefreshPolicy{
		StartOffset: _lateEvents,
		EndOffset:   min(bucket, time.Minute),
		Schedule:    min(max(bucket, 10*time.Second), 30*time.Minute),
	}
	if bucket >= _baseBucket {
		policy.StartOffset = _baseLateEvents
	}
	if derived(bucket) {
		policy.EndOffset = _baseLag
	}

	return policy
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
