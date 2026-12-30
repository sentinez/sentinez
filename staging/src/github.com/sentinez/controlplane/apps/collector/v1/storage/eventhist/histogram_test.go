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
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	tsstore "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _dialect = tsstore.Dialect{}

// _window a window of the queries of the tests: [1000, 3000) millis, of
// minutes.
var _window = histogram.Window{
	Interval: typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE,
	From:     time.UnixMilli(1000), To: time.UnixMilli(3000)}

// _view a view "v" of the events, read as an engine does: its counts are
// summed.
var _view = es.Table{
	Name: "v", TimeColumn: "bucket", Rolled: true,
	Read: func(p es.Part) string {
		if p.Fn == es.Count {
			return "sum(" + p.As + ")::BIGINT"
		}

		return string(p.Fn) + "(" + p.As + ")"
	},
}

// _events the table "t" of the events, timed by "ts".
var _events = es.Table{
	Name: "t", TimeColumn: "ts",
	Read: func(p es.Part) string { return string(p.Fn) + "(" + p.Expr + ")" },
}

// queryTest a case of a test of the sql of a query over _window.
type queryTest struct {
	name     string
	giveKey  string
	give     *histogram.Filter
	wantSql  string
	wantArgs []any
}

func TestBucketQueryView(t *testing.T) {
	for _, tt := range viewQueryTests() {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := bucketQuery(_view, _dialect, tt.giveKey, tt.give,
				_window).ToSql()

			require.NoError(t, err)
			assert.Equal(t, tt.wantSql, sql)
			assert.Equal(t, tt.wantArgs, args)
		})
	}
}

func viewQueryTests() []queryTest {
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

func TestBucketQueryEvents(t *testing.T) {
	for _, tt := range eventsQueryTests() {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := bucketQuery(_events, _dialect, tt.giveKey,
				tt.give, _window).ToSql()

			require.NoError(t, err)
			assert.Equal(t, tt.wantSql, sql)
			assert.Equal(t, tt.wantArgs, args)
		})
	}
}

// eventsQueryTests the cases of TestBucketQueryEvents: the events are
// bucketed on the fly.
func eventsQueryTests() []queryTest {
	return []queryTest{
		{
			name: "no filter, no key",
			wantSql: "SELECT time_bucket(60000::BIGINT, ts), " +
				"resource_id, 0, count(*) FROM t " +
				"WHERE ts >= ? AND ts < ? " +
				"GROUP BY time_bucket(60000::BIGINT, ts), resource_id " +
				"ORDER BY time_bucket(60000::BIGINT, ts), resource_id",
			wantArgs: []any{int64(1000), int64(3000)},
		},
		{
			name:    "filter and key",
			giveKey: "status",
			give:    &histogram.Filter{ResourceIds: []string{"r1"}},
			wantSql: "SELECT time_bucket(60000::BIGINT, ts), " +
				"resource_id, status, count(*) FROM t " +
				"WHERE ts >= ? AND ts < ? AND resource_id IN (?) " +
				"GROUP BY time_bucket(60000::BIGINT, ts), resource_id, " +
				"status ORDER BY time_bucket(60000::BIGINT, ts), " +
				"resource_id",
			wantArgs: []any{int64(1000), int64(3000), "r1"},
		},
	}
}

// views no views at all, or the one of an interval.
type views map[typepb.HistogramInterval]es.Table

func (v views) Best(histogram.Window, time.Time) (es.Table, bool) {
	return es.Table{}, false
}

func (v views) At(w histogram.Window) (es.Table, bool) {
	table, ok := v[w.Interval]

	return table, ok
}

func TestViewOf(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 30, 15, 0, time.UTC)
	give := &histogram.Filter{
		Resolution: typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS,
	}
	interval := typepb.HistogramInterval_HISTOGRAM_INTERVAL_30_MINUTES

	view, w, err := viewOf(views{interval: _view}, give, now)

	require.NoError(t, err)
	assert.Equal(t, _view.Name, view.Name)
	assert.Equal(t, histogram.Window{
		Interval: interval,
		From:     time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC),
		To:       time.Date(2026, 1, 2, 13, 0, 0, 0, time.UTC),
	}, w)
}

func TestViewOfUnknown(t *testing.T) {
	_, _, err := viewOf(views{}, &histogram.Filter{
		Resolution: typepb.HistogramResolution_HISTOGRAM_RESOLUTION_24_HOURS,
	}, time.Now())

	require.EqualError(t, err, "histogram: no view of interval 15")
}

// oneRow a row of a histogram: 60000 millis, resource "r", total 7.
type oneRow struct{ read bool }

func (r *oneRow) Next() bool { return !r.read }
func (r *oneRow) Err() error { return nil }

func (r *oneRow) Scan(dest ...any) error {
	r.read = true
	*dest[0].(*int64) = 60_000
	*dest[1].(*string) = "r"
	*dest[3].(*int64) = 7

	return nil
}

func TestScanPoints(t *testing.T) {
	var column any
	points, err := scanPoints(&oneRow{}, func(p *histogram.Point) any {
		column = &p.Key

		return column
	})

	require.NoError(t, err)
	require.Len(t, points, 1)
	assert.Same(t, &points[0].Key, column)
	assert.Equal(t, &histogram.Point{Time: time.UnixMilli(60_000).UTC(),
		ResourceId: "r", Total: 7}, points[0])
}
