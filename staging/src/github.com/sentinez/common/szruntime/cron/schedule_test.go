// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cron

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// next the first n times of s after start, as RFC 3339.
func next(s Schedule, start string, n int) []string {
	t, _ := time.Parse(time.RFC3339, start)

	times := make([]string, 0, n)
	for range n {
		t = s.Next(t)
		times = append(times, t.Format(time.RFC3339))
	}

	return times
}

type nextTest struct {
	name string
	give string
	from string
	want []string
}

func nextTests() []nextTest {
	return []nextTest{
		{
			name: "every day", give: "0 2 * * *",
			from: "2026-01-01T02:00:00Z",
			want: []string{"2026-01-02T02:00:00Z", "2026-01-03T02:00:00Z"},
		},
		{
			name: "every Monday", give: "0 9 * * 1",
			from: "2026-01-01T00:00:00Z",
			want: []string{"2026-01-05T09:00:00Z", "2026-01-12T09:00:00Z"},
		},
		{
			name: "hourly", give: "@hourly",
			from: "2026-01-01T00:17:42Z",
			want: []string{"2026-01-01T01:00:00Z", "2026-01-01T02:00:00Z"},
		},
		{
			name: "daily", give: "@daily",
			from: "2026-01-01T00:17:42Z",
			want: []string{"2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z"},
		},
		{
			name: "weekly", give: "@weekly",
			from: "2026-01-01T00:00:00Z",
			want: []string{"2026-01-04T00:00:00Z", "2026-01-11T00:00:00Z"},
		},
		{
			name: "monthly", give: "@monthly",
			from: "2026-01-01T00:00:00Z",
			want: []string{"2026-02-01T00:00:00Z", "2026-03-01T00:00:00Z"},
		},
	}
}

func TestParseNext(t *testing.T) {
	for _, tt := range nextTests() {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse(tt.give, nil)
			require.NoError(t, err)

			assert.Equal(t, tt.want, next(s, tt.from, len(tt.want)))
		})
	}
}

func clockChangeTests() []nextTest {
	return []nextTest{
		{
			name: "same wall clock time", give: "0 9 * * *",
			from: "2026-03-07T00:00:00Z",
			want: []string{
				"2026-03-07T09:00:00-05:00", "2026-03-08T09:00:00-04:00",
			},
		},
		{
			name: "a skipped time", give: "30 2 * * *",
			from: "2026-03-07T00:00:00Z",
			want: []string{
				"2026-03-07T02:30:00-05:00", "2026-03-09T02:30:00-04:00",
			},
		},
		{
			name: "a repeated time", give: "30 1 * * *",
			from: "2026-11-01T00:00:00Z",
			want: []string{
				"2026-11-01T01:30:00-04:00", "2026-11-01T01:30:00-05:00",
				"2026-11-02T01:30:00-05:00",
			},
		},
	}
}

// The clocks of New York go from 02:00 to 03:00 on March 8, 2026, and from
// 02:00 back to 01:00 on November 1.
func TestParseNextClockChange(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	for _, tt := range clockChangeTests() {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse(tt.give, loc)
			require.NoError(t, err)

			assert.Equal(t, tt.want, next(s, tt.from, len(tt.want)))
		})
	}
}

func TestParseRefuses(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{name: "empty", give: "", want: "empty spec"},
		{name: "seconds", give: "0 0 2 * * *", want: "expected exactly 5"},
		{name: "out of range", give: "60 * * * *", want: "above maximum"},
		{name: "unknown descriptor", give: "@noon", want: "descriptor"},
		{name: "interval", give: "@every 1h", want: errEvery.Error()},
		{name: "zone", give: "TZ=UTC 0 2 * * *", want: errTimeZone.Error()},
		{name: "zone only", give: "CRON_TZ=UTC", want: errTimeZone.Error()},
		{name: "February 30", give: "0 0 30 2 *", want: errNeverRuns.Error()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.give, nil)

			assert.ErrorContains(t, err, tt.want)
		})
	}
}

// startFor runs a job of spec that takes long, for d from midnight of a fake
// clock, and returns when it started.
func startFor(t *testing.T, spec string, long, d time.Duration) []string {
	t.Helper()

	s, err := Parse(spec, nil)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()

	var runs []string
	<-StartSchedule(ctx, s, func() {
		runs = append(runs, time.Now().UTC().Format(time.TimeOnly))
		time.Sleep(long)
	})

	return runs
}

func TestStartSchedule(t *testing.T) {
	tests := []struct {
		name string
		long time.Duration
		want []string
	}{
		{
			name: "not at startup",
			want: []string{"01:00:00", "02:00:00", "03:00:00"},
		},
		{
			name: "skips the times of a run in flight",
			long: 90 * time.Minute,
			want: []string{"01:00:00", "03:00:00"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := startFor(t, "@hourly", tt.long,
					3*time.Hour+30*time.Minute)

				assert.Equal(t, tt.want, got)
			})
		})
	}
}

// once a Schedule of a single time.
type once time.Time

func (o once) Next(t time.Time) time.Time {
	if t.Before(time.Time(o)) {
		return time.Time(o)
	}

	return time.Time{}
}

func TestStartScheduleEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runs int
		<-StartSchedule(t.Context(), once(time.Now().Add(time.Hour)),
			func() { runs++ })

		assert.Equal(t, 1, runs)
	})
}
