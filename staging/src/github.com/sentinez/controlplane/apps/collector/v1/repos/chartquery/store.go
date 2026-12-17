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
	"time"

	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/query"
)

// AggFn is an aggregate function whose values merge: that of two sets of
// rows gives the one of both, so the views of wider buckets are made of
// those of narrower ones.
type AggFn string

const (
	Count AggFn = "count"
	Sum   AggFn = "sum"
	Min   AggFn = "min"
	Max   AggFn = "max"
)

// Part is a column of the views of a Rollup: Fn of Expr over the events of
// a bucket, held under As.
type Part struct {
	Fn   AggFn
	Expr string
	As   string
}

// Total the part every view holds: the number of events of a row.
var Total = Part{Fn: Count, Expr: "*", As: "total"}

// ViewDef the views of a Rollup, one per level, as a Store creates them:
// grouped by the bucket, the owner of the events, then GroupBy.
type ViewDef struct {
	// Name of the views among those of the events.
	Name    string
	GroupBy []string
	// Parts the columns of the views, Total aside.
	Parts []Part
}

// Table is what the rows of a chart are read from: the events, or a view
// of them.
type Table struct {
	Name dbx.Table
	// TimeColumn the time of a row: that of an event, or the start of the
	// bucket of a view.
	TimeColumn string
	// Read the SQL of a Part over a group of the rows.
	Read func(Part) string
}

// Views are those of a ViewDef, one per level.
type Views interface {
	// Best the view of the widest buckets making those of w, whose rows are
	// kept at now; false when none holds them.
	Best(w histogram.Window, now time.Time) (Table, bool)
}

// Store is the storage of the events a Reader charts: their table, the
// views of their histogram and Rollups, and the SQL of its time buckets.
type Store interface {
	// Events the table of the events.
	Events() Table
	// Histogram the views of the histogram of the events, and the column
	// they are keyed by, none when empty.
	Histogram() (key string, views Views)
	// OpenViews creates, or syncs, the views of def, one per level; levels
	// are the narrowest first.
	OpenViews(ctx context.Context, def ViewDef,
		levels []histogram.Interval) (Views, error)
	// BucketOf the SQL of the start, in millis, of the bucket of width of
	// the time column of a Table.
	BucketOf(width time.Duration, column string) string
	// CollectRows runs b, its rows scanned by scan.
	CollectRows(ctx context.Context, b query.Query,
		scan dbx.ScanFn[chart.Row]) ([]*chart.Row, error)
}
