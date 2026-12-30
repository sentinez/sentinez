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
	"slices"
	"testing"
	"time"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// windowTest a case of TestFilterWindow.
type windowTest struct {
	name     string
	give     *Filter
	giveSpec typepb.HistogramResolution
	wantFrom time.Time
	wantTo   time.Time
	// wantCount the buckets of the window
	wantCount     int
	wantTruncated bool
}

func TestFilterWindow(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 30, 15, 0, time.UTC)

	for _, tt := range slices.Concat(windowTests(), windowFromTests(),
		windowEdgeTests()) {
		t.Run(tt.name, func(t *testing.T) {
			spec := _resolutions[tt.giveSpec]
			w := tt.give.window(spec, now)

			assert.Equal(t, tt.wantFrom, w.From)
			assert.Equal(t, tt.wantTo, w.To)
			assert.Equal(t, tt.wantCount, w.Count())
			assert.Equal(t, tt.wantTruncated, w.Truncated)
		})
	}
}

// windowTests the windows ending with the current bucket of 12:30:15,
// before To, from From.
func windowTests() []windowTest {
	at := func(h, m, s int) time.Time {
		return time.Date(2026, 1, 2, h, m, s, 0, time.UTC)
	}

	return []windowTest{
		{
			name: "2 days until now", give: nil, giveSpec: _res2d,
			wantFrom:  at(13, 0, 0).Add(-48 * time.Hour),
			wantTo:    at(13, 0, 0),
			wantCount: 48,
		},
		{
			name: "1 hour until now", give: &Filter{}, giveSpec: _res1h,
			wantFrom: at(11, 31, 0), wantTo: at(12, 31, 0),
			wantCount: 60,
		},
		{
			name: "5 minutes until now", give: &Filter{}, giveSpec: _res5m,
			wantFrom: at(12, 25, 20), wantTo: at(12, 30, 20),
			wantCount: 30,
		},
		{
			name:     "on a bucket start, to excluded",
			give:     &Filter{To: at(10, 0, 0)},
			giveSpec: _res1h,
			wantFrom: at(9, 0, 0), wantTo: at(10, 0, 0),
			wantCount: 60,
		},
	}
}

// windowFromTests the windows read from From, and the capped ones.
func windowFromTests() []windowTest {
	at := func(h, m, s int) time.Time {
		return time.Date(2026, 1, 2, h, m, s, 0, time.UTC)
	}

	return []windowTest{
		{
			name:     "from before the span is honoured",
			give:     &Filter{From: at(1, 0, 0), To: at(10, 0, 30)},
			giveSpec: _res1h,
			wantFrom: at(1, 0, 0), wantTo: at(10, 1, 0),
			wantCount: 541,
		},
		{
			name:     "to only",
			give:     &Filter{To: at(10, 0, 30)},
			giveSpec: _res1h,
			wantFrom: at(9, 1, 0), wantTo: at(10, 1, 0),
			wantCount: 60,
		},
		{
			name:     "from rounded down, until now",
			give:     &Filter{From: at(9, 12, 30)},
			giveSpec: _res1h,
			wantFrom: at(9, 12, 0), wantTo: at(12, 31, 0),
			wantCount: 199,
		},
	}
}

// windowEdgeTests the windows From does not move or moves too far.
func windowEdgeTests() []windowTest {
	at := func(h, m, s int) time.Time {
		return time.Date(2026, 1, 2, h, m, s, 0, time.UTC)
	}

	return []windowTest{
		{
			name:     "from after the end falls back to the span",
			give:     &Filter{From: at(13, 0, 0)},
			giveSpec: _res1h,
			wantFrom: at(11, 31, 0), wantTo: at(12, 31, 0),
			wantCount: 60,
		},
		{
			name: "capped to the latest buckets",
			give: &Filter{
				From: time.Date(2025, 12, 30, 12, 0, 0, 0, time.UTC),
			},
			giveSpec: _res1h,
			wantFrom: time.Date(2026, 1, 1, 19, 51, 0, 0, time.UTC),
			wantTo:   at(12, 31, 0), wantCount: MaxBuckets,
			wantTruncated: true,
		},
	}
}

func TestWindowFill(t *testing.T) {
	at := func(millis int64) time.Time { return time.UnixMilli(millis) }
	w := Window{Interval: _int10s, From: at(10_000), To: at(30_000)}
	points := []*Point{
		{Time: at(20_000), ResourceId: "r1", Key: 500, Total: 3},
		{Time: at(10_000), ResourceId: "r1", Key: 200, Total: 7},
	}

	got := w.Fill(points, []string{"r2", "r1"})

	assert.Equal(t, []*Point{
		{Time: at(10_000), ResourceId: "r1", Key: 200, Total: 7},
		{Time: at(10_000), ResourceId: "r1", Key: 500},
		{Time: at(10_000), ResourceId: "r2"},
		{Time: at(20_000), ResourceId: "r1", Key: 200},
		{Time: at(20_000), ResourceId: "r1", Key: 500, Total: 3},
		{Time: at(20_000), ResourceId: "r2"},
	}, got)
}

func TestWindowFillEmpty(t *testing.T) {
	w := Window{Interval: _int10s, From: time.UnixMilli(0),
		To: time.UnixMilli(30_000)}

	assert.Empty(t, w.Fill(nil, nil))
}

func TestFilterResolve(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	filter := &Filter{From: now.Add(-3 * time.Hour)}

	got := filter.Resolve(now)

	// the range is read from its start to the end of the current bucket
	want := Window{
		Interval: _int5m,
		From:     now.Add(-3 * time.Hour),
		To:       now.Add(5 * time.Minute),
	}
	assert.Equal(t, _res3h, filter.Resolution)
	assert.Equal(t, want, got)
	assert.Equal(t, want.From, filter.From)
	assert.Equal(t, want.To, filter.To)
}

func TestFilterResolveKeepsWindow(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	filter := &Filter{From: now.Add(-3 * time.Hour)}
	got := filter.Resolve(now)

	// a later read, in the next bucket, reads the window returned
	w, err := WindowOf(filter, now.Add(5*time.Minute))

	require.NoError(t, err)
	assert.Equal(t, got.From, w.From)
	assert.Equal(t, got.To, w.To)
}

func TestFilterResolveUnknown(t *testing.T) {
	got := (&Filter{Resolution: 99}).Resolve(time.Now())

	assert.Equal(t, Window{}, got)
}

// resolutionTest a case of TestFilterResolution.
type resolutionTest struct {
	name string
	give *Filter
	want typepb.HistogramResolution
}

func TestFilterResolution(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

	for _, tt := range resolutionTests(now) {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.give.resolution(now))
		})
	}
}

// resolutionTests the filters of ranges relative to now.
func resolutionTests(now time.Time) []resolutionTest {
	return append([]resolutionTest{
		{name: "nil", give: nil, want: _res1h},
		{name: "set", give: &Filter{Resolution: _res24h}, want: _res24h},
		{name: "unbounded", give: &Filter{}, want: _res1h},
		{
			name: "inverted",
			give: &Filter{From: now, To: now.Add(-time.Minute)},
			want: _res1h,
		},
	}, slices.Concat(rangeResolutionTests(now),
		toleranceResolutionTests(now))...)
}

// rangeResolutionTests the filters of a range picking the Resolution.
func rangeResolutionTests(now time.Time) []resolutionTest {
	return []resolutionTest{
		{
			name: "zoom",
			give: &Filter{
				From: now.Add(-10 * time.Minute),
				To:   now.Add(-5 * time.Minute),
			},
			want: _res5m,
		},
		{
			name: "zoom until now",
			give: &Filter{From: now.Add(-time.Minute)},
			want: _res5m,
		},
		{name: "wide", give: &Filter{From: now.Add(-time.Hour)}, want: _res1h},
		{
			name: "expired seconds",
			give: &Filter{
				From: now.Add(-8 * 24 * time.Hour),
				To:   now.Add(-8*24*time.Hour + time.Minute),
			},
			want: _res30m,
		},
		{
			name: "beyond the longest",
			give: &Filter{From: now.Add(-60 * 24 * time.Hour)},
			want: _res30d,
		},
	}
}

// toleranceResolutionTests the ranges longer than a Resolution: by up to
// one of its buckets they keep it, else take the next one.
func toleranceResolutionTests(now time.Time) []resolutionTest {
	week := 7 * 24 * time.Hour

	return []resolutionTest{
		{
			name: "7 days and a bucket",
			give: &Filter{From: now.Add(-week - 3*time.Hour)},
			want: _res7d,
		},
		{
			name: "7 days and more than a bucket",
			give: &Filter{From: now.Add(-week - 4*time.Hour)},
			want: _res30d,
		},
	}
}

func TestWindowRefined(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := Window{Interval: _int30m, From: from, To: from.Add(24 * time.Hour)}
	tests := []struct {
		name          string
		give          typepb.HistogramInterval
		wantInterval  typepb.HistogramInterval
		wantCount     int
		wantTruncated bool
	}{
		{"unspecified", _intUnspecified, _int30m, 48, false},
		{"same", _int30m, _int30m, 48, false},
		{"5 minutes", _int5m, _int5m, 288, false},
		{"10 seconds, capped", _int10s, _int10s, MaxBuckets, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := day.Refined(tt.give)

			require.NoError(t, err)
			assert.Equal(t, tt.wantInterval, got.Interval)
			assert.Equal(t, tt.wantCount, got.Count())
			assert.Equal(t, tt.wantTruncated, got.Truncated)
			assert.Equal(t, day.To, got.To)
		})
	}
}

func TestWindowRefinedRejects(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	w := Window{Interval: _int15m, From: from, To: from.Add(12 * time.Hour)}

	for _, give := range []typepb.HistogramInterval{_int10m, _int1h, 99} {
		_, err := w.Refined(give)

		assert.ErrorIs(t, err, ErrNotRefinement, give)
	}
}
