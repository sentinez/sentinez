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

package eventhist

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/query"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
)

// Values the views of the events counted per bucket, resource and value of a
// column, ex: the client ips: both the values and their number are exact.
type Values struct {
	src     es.Source
	dialect es.Dialect
	views   es.Views
	column  string
}

// Views the views of v.
func (v *Values) Views() es.Views {
	return v.views
}

// OpenValues returns the Values of column, a TEXT column of the events of
// src, its views synced on the way; they are named after it.
func OpenValues(ctx context.Context, src es.Source, d es.Dialect,
	column string) (*Values, error) {
	views, err := src.OpenViews(ctx,
		es.ViewDef{Name: column, GroupBy: []string{column}},
		histogram.Intervals())
	if err != nil {
		return nil, err
	}

	return &Values{src: src, dialect: d, views: views, column: column}, nil
}

// Points the events per bucket, resource and value (Point.Value) of
// filter, nil included: oldest bucket first, then the most frequent value;
// the buckets without events have none.
func (v *Values) Points(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	view, w, err := viewOf(v.views, filter, time.Now())
	if err != nil {
		return nil, err
	}

	return es.Collect(ctx, v.src,
		valuesQuery(view, v.dialect, v.column, filter, w), scanValue)
}

// Distinct the number of distinct values per bucket and resource of
// filter, nil included, oldest first: one per bucket and resource, 0 when
// the bucket has no event; Point.Key is 0.
func (v *Values) Distinct(ctx context.Context,
	filter *histogram.Filter) ([]*histogram.Point, error) {
	view, w, err := viewOf(v.views, filter, time.Now())
	if err != nil {
		return nil, err
	}

	points, err := es.Collect(ctx, v.src,
		distinctQuery(view, v.dialect, v.column, filter, w), scanKey)
	if err != nil {
		return nil, err
	}

	return w.Fill(points, filter.Resources()), nil
}

// valuesQuery sums the totals of the view per bucket, resource and value
// of column, the most frequent value first.
func valuesQuery(view es.Table, d es.Dialect, column string,
	filter *histogram.Filter, w histogram.Window) sq.SelectBuilder {
	return bucketQuery(view, d, column, filter, w).
		OrderBy(view.Read(es.Total)+" DESC", column)
}

// distinctQuery counts the distinct values of column per bucket and
// resource of the view: over the tenants, a value of several counted once.
func distinctQuery(view es.Table, d es.Dialect, column string,
	filter *histogram.Filter, w histogram.Window) sq.SelectBuilder {
	total := d.Cast(query.CountDistinct(column), dbx.Int8)

	return groupedQuery(view, d, "", total, filter, w)
}
