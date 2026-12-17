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

// Package tschartquery is the chartquery.Store of an event hypertable of
// TimescaleDB: its views are continuous aggregates.
package tschartquery

import (
	"context"
	"time"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/dbx/query"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var (
	_ chartquery.Store = (*Store)(nil)
	_ chartquery.Views = views{}
)

// Store the chartquery.Store of a hypertable and its histogram.
type Store struct {
	conf *settingpb.Config
	ht   timescale.Hypertable
	db   dbx.Database[chart.Row]
	hist *tshistogram.Histogram
}

// views the chartquery.Views of continuous aggregates.
type views struct {
	views *tshistogram.Views
}

// New returns the Store of ht, which must exist (synced by its repo), and of
// hist, its histogram.
func New(ctx context.Context, conf *settingpb.Config, ht timescale.Hypertable,
	hist *tshistogram.Histogram) (*Store, error) {
	ht, err := ht.Normalized()
	if err != nil {
		return nil, err
	}

	db, err := postgres.Open[chart.Row](ctx, conf,
		dbx.Schema{Table: ht.Schema.Table}, postgres.NoSync)
	if err != nil {
		return nil, err
	}

	return &Store{conf: conf, ht: ht, db: db, hist: hist}, nil
}

// Events implements chartquery.Store.
func (s *Store) Events() chartquery.Table {
	return chartquery.Table{Name: s.db.Table(), TimeColumn: s.ht.TimeColumn,
		Read: readEvents}
}

// Histogram implements chartquery.Store.
func (s *Store) Histogram() (string, chartquery.Views) {
	return s.hist.Key(), views{views: s.hist.Views()}
}

// OpenViews implements chartquery.Store: the continuous aggregates of def,
// of the events of the hypertable.
func (s *Store) OpenViews(ctx context.Context, def chartquery.ViewDef,
	levels []histogram.Interval) (chartquery.Views, error) {
	opened, err := tshistogram.NewViews(ctx, s.conf, tshistogram.ViewDef{
		Source:     s.ht,
		Name:       def.Name,
		GroupBy:    def.GroupBy,
		Aggregates: aggregates(def.Parts),
	}, levels)
	if err != nil {
		return nil, err
	}

	return views{views: opened}, nil
}

// BucketOf implements chartquery.Store.
func (s *Store) BucketOf(width time.Duration, column string) string {
	return s.ht.BucketOf(width, column)
}

// CollectRows implements chartquery.Store.
func (s *Store) CollectRows(ctx context.Context, b query.Query,
	scan dbx.ScanFn[chart.Row]) ([]*chart.Row, error) {
	return s.db.CollectRows(ctx, b, scan)
}

// Best implements chartquery.Views.
func (v views) Best(w histogram.Window,
	now time.Time) (chartquery.Table, bool) {
	table, ok := v.views.Best(w, now)
	if !ok {
		return chartquery.Table{}, false
	}

	return chartquery.Table{Name: table, TimeColumn: timescale.BucketColumn,
		Read: readView}, true
}

// aggregate the column of a view holding p.
func aggregate(p chartquery.Part) timescale.Aggregate {
	return timescale.Aggregate{
		Fn: timescale.AggFn(p.Fn), Expr: p.Expr, As: p.As}
}

// aggregates those of parts.
func aggregates(parts []chartquery.Part) []timescale.Aggregate {
	aggs := make([]timescale.Aggregate, 0, len(parts))
	for _, p := range parts {
		aggs = append(aggs, aggregate(p))
	}

	return aggs
}

// readEvents the SQL of p over events.
func readEvents(p chartquery.Part) string {
	return aggregate(p).SQL()
}

// readView the SQL of p over rows of a view.
func readView(p chartquery.Part) string {
	return aggregate(p).MergedSQL()
}
