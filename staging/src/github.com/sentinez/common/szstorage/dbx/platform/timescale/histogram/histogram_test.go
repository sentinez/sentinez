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

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/common/szstorage/dbx/platform/timescale"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_int10s = typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_SECONDS
	_int1m  = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE
	_int30m = typepb.HistogramInterval_HISTOGRAM_INTERVAL_30_MINUTES
	_int1h  = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_HOUR
)

// _window a window of the queries of the tests: [1000, 3000) millis.
var _window = histogram.Window{
	From: time.UnixMilli(1000), To: time.UnixMilli(3000)}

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
	def := ViewDef{
		Source: timescale.Hypertable{
			Schema:     dbx.Schema{Table: "a.events"},
			TimeColumn: "ts",
			Retention:  30 * 24 * time.Hour,
		},
		GroupBy: []string{"status"},
	}

	for _, tt := range viewSchemaTests(def.Source.Retention) {
		t.Run(tt.wantName.String(), func(t *testing.T) {
			view := def.schema(intervalOf(t, tt.give))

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
			give:        ViewDef{Source: source},
			wantName:    "a.events.1m",
			wantGroupBy: []string{"resource_id", "tenant_id"},
		},
		{
			name:        "spec with key",
			give:        ViewDef{Source: source, GroupBy: []string{"k"}},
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

func TestViewsAt(t *testing.T) {
	hour := &timescale.View[histogram.Point]{}

	_, ok := viewsOf(_int30m, hour).At(_int1h)
	assert.False(t, ok)

	_, ok = (&Views{}).At(_int30m)
	assert.False(t, ok)
}
