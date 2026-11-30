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
	"testing"
	"time"

	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_res24h = typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS

	_int10s = typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_SECONDS
	_int1m  = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE
	_int30m = typepb.HistogramInterval_HISTOGRAM_INTERVAL_30_MINUTES
	_int1h  = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_HOUR
)

// _window a window of the queries of the tests: [1000, 3000) millis.
var _window = histogram.Window{
	From: time.UnixMilli(1000), To: time.UnixMilli(3000)}

// queryTest a case of a test of the sql of a query of a view "v" over
// _window.
type queryTest struct {
	name     string
	giveKey  string
	give     *histogram.Filter
	wantSql  string
	wantArgs []any
}

func TestPointsQuery(t *testing.T) {
	for _, tt := range pointsQueryTests() {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := pointsQuery("v", tt.giveKey, tt.give,
				_window).ToSql()

			require.NoError(t, err)
			assert.Equal(t, tt.wantSql, sql)
			assert.Equal(t, tt.wantArgs, args)
		})
	}
}

func pointsQueryTests() []queryTest {
	return []queryTest{
		{
			name: "no filter, no key",
			wantSql: "SELECT bucket, resource_id, 0, sum(total)::BIGINT " +
				"FROM v WHERE bucket >= ? AND bucket < ? " +
				"GROUP BY bucket, resource_id " +
				"ORDER BY bucket, resource_id",
			wantArgs: []any{int64(1000), int64(3000)},
		},
		{
			name:    "filter and key",
			giveKey: "status",
			give: &histogram.Filter{
				ResourceIds: []string{"r1", "r2"},
				TenantIds:   []string{"t1"},
			},
			wantSql: "SELECT bucket, resource_id, status, " +
				"sum(total)::BIGINT FROM v " +
				"WHERE bucket >= ? AND bucket < ? " +
				"AND resource_id IN (?,?) AND tenant_id IN (?) " +
				"GROUP BY bucket, resource_id, status " +
				"ORDER BY bucket, resource_id",
			wantArgs: []any{int64(1000), int64(3000), "r1", "r2", "t1"},
		},
	}
}

func TestBucketQuerySource(t *testing.T) {
	src := bucketSource{
		table:  "t",
		bucket: "time_bucket(1000::BIGINT, ts)",
		time:   "ts",
	}

	for _, tt := range sourceQueryTests() {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := bucketQuery(src, tt.giveKey, "count(*)",
				tt.give, _window).ToSql()

			require.NoError(t, err)
			assert.Equal(t, tt.wantSql, sql)
			assert.Equal(t, tt.wantArgs, args)
		})
	}
}

// sourceQueryTests the cases of TestBucketQuerySource, of a table "t"
// timed by "ts".
func sourceQueryTests() []queryTest {
	return []queryTest{
		{
			name: "no filter, no key",
			wantSql: "SELECT time_bucket(1000::BIGINT, ts), " +
				"resource_id, 0, count(*) FROM t " +
				"WHERE ts >= ? AND ts < ? " +
				"GROUP BY time_bucket(1000::BIGINT, ts), resource_id " +
				"ORDER BY time_bucket(1000::BIGINT, ts), resource_id",
			wantArgs: []any{int64(1000), int64(3000)},
		},
		{
			name:    "filter and key",
			giveKey: "status",
			give:    &histogram.Filter{ResourceIds: []string{"r1"}},
			wantSql: "SELECT time_bucket(1000::BIGINT, ts), " +
				"resource_id, status, count(*) FROM t " +
				"WHERE ts >= ? AND ts < ? AND resource_id IN (?) " +
				"GROUP BY time_bucket(1000::BIGINT, ts), resource_id, " +
				"status ORDER BY time_bucket(1000::BIGINT, ts), " +
				"resource_id",
			wantArgs: []any{int64(1000), int64(3000), "r1"},
		},
	}
}

// viewSchemaTest a case of TestViewSchema.
type viewSchemaTest struct {
	give       time.Duration
	wantName   dbx.Table
	wantBucket time.Duration
	wantKeep   time.Duration
	wantLate   time.Duration
	wantEnd    time.Duration
	wantParent dbx.Table
}

func TestViewSchema(t *testing.T) {
	spec := Spec{
		Source: timescale.Hypertable{
			Schema:     dbx.Schema{Table: "a.events"},
			TimeColumn: "ts",
			Retention:  30 * 24 * time.Hour,
		},
		Key: "status",
	}

	for _, tt := range viewSchemaTests(spec.Source.Retention) {
		t.Run(tt.wantName.String(), func(t *testing.T) {
			view := spec.def().schema(intervalOf(t, tt.give))

			assert.Equal(t, tt.wantName, view.Name)
			assert.Equal(t, tt.wantBucket, view.Bucket)
			assert.Equal(t,
				[]string{"resource_id", "tenant_id", "status"},
				view.GroupBy)
			assert.True(t, view.RealTime)
			assert.Equal(t, tt.wantKeep, view.Retention)
			assert.Equal(t, tt.wantLate, view.Refresh.StartOffset)
			assert.Equal(t, tt.wantEnd, view.Refresh.EndOffset)
			assert.Equal(t, tt.wantParent, view.Parent)
			assert.Equal(t, []timescale.Aggregate{Total},
				view.Aggregates)
		})
	}
}

// viewSchemaTests the views of a source kept for sourceKeep.
func viewSchemaTests(sourceKeep time.Duration) []viewSchemaTest {
	return []viewSchemaTest{
		{
			give: time.Minute, wantName: "a.events.1m",
			wantBucket: time.Minute, wantKeep: sourceKeep,
			wantLate: _lateEvents, wantEnd: time.Minute,
		},
		{
			give: time.Hour, wantName: "a.events.1h",
			wantBucket: time.Hour, wantKeep: sourceKeep,
			wantLate: 3 * 24 * time.Hour, wantEnd: 15 * time.Minute,
			wantParent: "a.events.5m",
		},
		{
			give: _baseBucket, wantName: "a.events.5m",
			wantBucket: 5 * time.Minute, wantKeep: sourceKeep,
			wantLate: 3 * 24 * time.Hour, wantEnd: time.Minute,
		},
		{
			give: 10 * time.Second, wantName: "a.events.10s",
			wantBucket: 10 * time.Second, wantKeep: 7 * 24 * time.Hour,
			wantLate: _lateEvents, wantEnd: 10 * time.Second,
		},
	}
}

// the views exist under these names: a change would create others.
func TestViewSuffixes(t *testing.T) {
	var got []string
	for _, interval := range histogram.Intervals() {
		got = append(got, suffixOf(interval.Bucket))
	}

	assert.Equal(t, []string{"10s", "30s", "1m", "5m", "10m", "15m", "30m",
		"1h", "3h", "12h"}, got)
}

func TestRefreshOf(t *testing.T) {
	tests := []struct {
		name string
		give time.Duration
		want timescale.RefreshPolicy
	}{
		{"minutes", time.Minute, timescale.RefreshPolicy{
			StartOffset: 2 * time.Hour, EndOffset: time.Minute,
			Schedule: time.Minute}},
		{"base", _baseBucket, timescale.RefreshPolicy{
			StartOffset: 72 * time.Hour, EndOffset: time.Minute,
			Schedule: 5 * time.Minute}},
		{"made of the base", time.Hour, timescale.RefreshPolicy{
			StartOffset: 72 * time.Hour, EndOffset: 15 * time.Minute,
			Schedule: 30 * time.Minute}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, refreshOf(tt.give))
		})
	}
}

// the views made of the base one are of whole buckets of it.
func TestDerivedIntervals(t *testing.T) {
	for _, i := range histogram.Intervals() {
		if derived(i.Bucket) {
			assert.Zero(t, i.Bucket%_baseBucket, i.Bucket)
		}
	}
}

// intervalOf the Interval of bucket.
func intervalOf(t *testing.T, bucket time.Duration) histogram.Interval {
	t.Helper()

	for _, i := range histogram.Intervals() {
		if i.Bucket == bucket {
			return i
		}
	}
	require.Fail(t, "no interval", bucket)

	return histogram.Interval{}
}

// viewNameTest a case of TestViewSchemaName.
type viewNameTest struct {
	name        string
	give        ViewDef
	wantName    dbx.Table
	wantGroupBy []string
}

func TestViewSchemaName(t *testing.T) {
	for _, tt := range viewNameTests() {
		t.Run(tt.name, func(t *testing.T) {
			view := tt.give.schema(intervalOf(t, time.Minute))

			assert.Equal(t, tt.wantName, view.Name)
			assert.Equal(t, tt.wantGroupBy, view.GroupBy)
		})
	}
}

func viewNameTests() []viewNameTest {
	source := timescale.Hypertable{Schema: dbx.Schema{Table: "a.events"}}

	return []viewNameTest{
		{
			name:        "spec without key",
			give:        Spec{Source: source}.def(),
			wantName:    "a.events.1m",
			wantGroupBy: []string{"resource_id", "tenant_id"},
		},
		{
			name:        "spec with key",
			give:        Spec{Source: source, Key: "k"}.def(),
			wantName:    "a.events.1m",
			wantGroupBy: []string{"resource_id", "tenant_id", "k"},
		},
		{
			name: "named",
			give: ViewDef{
				Source: source, Name: "client_ip",
				GroupBy: []string{"client_ip"},
			},
			wantName: "a.events.client_ip.1m",
			wantGroupBy: []string{
				"resource_id", "tenant_id", "client_ip",
			},
		},
	}
}

func viewsOf(interval typepb.HistogramInterval,
	view *timescale.View[histogram.Point]) *Views {
	return &Views{views: views{interval: view}}
}

func TestHolds(t *testing.T) {
	now := time.Now()
	week := 7 * 24 * time.Hour
	minutes := histogram.Interval{Bucket: time.Minute, Retention: week}
	hours := histogram.Interval{Bucket: time.Hour}
	tests := []struct {
		name     string
		give     histogram.Interval
		giveOf   typepb.HistogramInterval
		giveFrom time.Time
		want     bool
	}{
		{"same", minutes, _int1m, now, true},
		{"wider", minutes, _int30m, now, true},
		{"narrower", hours, _int30m, now, false},
		{"kept", minutes, _int1m, now.Add(-week), true},
		{"dropped", minutes, _int1m, now.Add(-week - 1), false},
		{"as long as the events", hours, _int1h, now.Add(-2 * week), true},
		{"no window", hours, 0, now, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := histogram.Window{Interval: tt.giveOf, From: tt.giveFrom}

			assert.Equal(t, tt.want, holds(tt.give, w, now))
		})
	}
}

func TestViewsOf(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 30, 15, 0, time.UTC)
	hour := &timescale.View[histogram.Point]{}

	view, w, err := viewsOf(_int30m, hour).of(
		&histogram.Filter{Resolution: _res24h}, now)

	require.NoError(t, err)
	assert.Same(t, hour, view)
	assert.Equal(t, histogram.Window{
		Interval: _int30m,
		From:     time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC),
		To:       time.Date(2026, 1, 2, 13, 0, 0, 0, time.UTC),
	}, w)
}

func TestViewsOfUnknown(t *testing.T) {
	_, _, err := (&Views{}).of(
		&histogram.Filter{Resolution: _res24h}, time.Now())

	require.EqualError(t, err, "histogram: no view of interval 15")
}
