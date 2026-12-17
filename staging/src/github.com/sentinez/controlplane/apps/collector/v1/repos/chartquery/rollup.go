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
	"fmt"
	"slices"
	"time"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Rollup is continuous aggregates of the events: their number and measures
// per bucket, resource, tenant, value of Fields and of the key of the
// histogram, the most common filter. The charts that name no other field
// read it.
//
// Its views are created once: another list of Fields needs another Name.
type Rollup struct {
	// Name inserted in the view names: <table>.by.<name>.5m.
	Name string
	// Fields the names of the dimensions, columns of the table. An array is
	// kept whole, its elements are split by the queries.
	Fields []string
}

// _minutesRetention how long the buckets of minutes, the most rows, are kept:
// only the latest charts read them.
const _minutesRetention = 7 * 24 * time.Hour

// _levels the views of every Rollup, the narrowest buckets first: each bucket
// of a chart, of a minute or more, is made of whole ones.
var _levels = []histogram.Interval{
	{
		Interval:  typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE,
		Bucket:    time.Minute,
		Retention: _minutesRetention,
	},
	{
		Interval: typepb.HistogramInterval_HISTOGRAM_INTERVAL_5_MINUTES,
		Bucket:   5 * time.Minute,
	},
	{
		Interval: typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_HOUR,
		Bucket:   time.Hour,
	},
}

// rollup is an opened Rollup, or the histogram.
type rollup struct {
	fields []string
	// measures whether the views hold the Measures of the Spec.
	measures bool
	views    *tshistogram.Views
}

// covers whether the views of r hold what st is computed of.
func (r rollup) covers(st *statement) bool {
	if st.measured && !r.measures {
		return false
	}

	return !slices.ContainsFunc(st.fields, func(name string) bool {
		return !slices.Contains(r.fields, name)
	})
}

// openRollups the views the charts of s read, the cheapest first: those of
// hist, then of its Rollups, created, or synced, on the way.
func (s Spec) openRollups(ctx context.Context, conf *settingpb.Config,
	hist *tshistogram.Histogram) ([]rollup, error) {
	opened := []rollup{{fields: keyed(nil, hist.Key()), views: hist.Views()}}
	for _, r := range s.Rollups {
		r.Fields = keyed(r.Fields, hist.Key())
		def, err := s.viewDef(r)
		if err != nil {
			return nil, err
		}

		views, err := tshistogram.NewViews(ctx, conf, def, _levels)
		if err != nil {
			return nil, err
		}
		opened = append(opened, rollup{
			fields: r.Fields, measures: true, views: views})
	}

	return opened, nil
}

// keyed fields, and key when there is one.
func keyed(fields []string, key string) []string {
	if key == "" {
		return fields
	}

	return append(slices.Clone(fields), key)
}

// viewDef the views of r. Its fields are columns: the views hold them under
// their name, the expression the queries read.
func (s Spec) viewDef(r Rollup) (tshistogram.ViewDef, error) {
	for _, name := range r.Fields {
		field, err := s.Columns.Field(name)
		if err != nil {
			return tshistogram.ViewDef{}, fmt.Errorf("rollup %s: %w",
				r.Name, err)
		}
		if field.Expr != name {
			return tshistogram.ViewDef{}, fmt.Errorf(
				"rollup %s: %s is not a column", r.Name, name)
		}
	}

	def := tshistogram.ViewDef{
		Source: s.Hypertable, Name: "by." + r.Name, GroupBy: r.Fields}
	for _, m := range s.Measures {
		for _, fn := range []timescale.AggFn{timescale.Sum,
			timescale.Count, timescale.Min, timescale.Max} {
			def.Aggregates = append(def.Aggregates, part(m.Field, fn))
		}
		def.Aggregates = append(def.Aggregates, bucketParts(m)...)
	}

	return def, nil
}

// part the column of the views holding fn of the measure field.
func part(field eventsql.Field, fn timescale.AggFn) timescale.Aggregate {
	return timescale.Aggregate{
		Fn: fn, Expr: field.Expr, As: field.Name + "_" + string(fn)}
}
