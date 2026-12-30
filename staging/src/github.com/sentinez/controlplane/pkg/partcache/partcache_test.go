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

package partcache

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_minute  = typepb.HistogramInterval_HISTOGRAM_INTERVAL_1_MINUTE
	_seconds = typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_SECONDS
	_hours   = typepb.HistogramInterval_HISTOGRAM_INTERVAL_3_HOURS
)

// _testNow the start of a partition of minutes.
var _testNow = time.Date(2026, time.May, 10, 12, 0, 0, 0, time.UTC)

type point struct{ at time.Time }

// store a point per bucket, and the windows read.
type store struct {
	read []histogram.Window
	err  error
}

func (s *store) load(_ context.Context,
	w histogram.Window) ([]*point, error) {
	s.read = append(s.read, w)
	if s.err != nil {
		return nil, s.err
	}

	return pointsOf(w), nil
}

func pointsOf(w histogram.Window) []*point {
	var points []*point
	for at := w.From; at.Before(w.To); at = at.Add(w.Bucket()) {
		points = append(points, &point{at: at})
	}

	return points
}

func (s *store) series(name string) Series[point] {
	return Series[point]{
		Key:  KeyOf(name),
		Time: func(p *point) time.Time { return p.at },
		Size: func(*point) int64 { return 24 },
		Load: s.load,
	}
}

// clock a Cache whose now is moved by hand.
type clock struct{ now time.Time }

func cacheAt(now time.Time, size int64) (*Cache, *clock) {
	at := &clock{now: now}

	return &Cache{entries: newLRU(size),
		now: func() time.Time { return at.now }}, at
}

func minutes(from, to int) histogram.Window {
	return histogram.Window{Interval: _minute,
		From: _testNow.Add(time.Duration(from) * time.Minute),
		To:   _testNow.Add(time.Duration(to) * time.Minute)}
}

func TestKeyOfTellsPartsApart(t *testing.T) {
	lists := [][]string{
		nil, {""}, {"", ""}, {"ab"}, {"a", "b"}, {"a,b"}, {"a:b"},
		{"a\x00b"}, {"b", "a"}, {"\x00\x00\x00\x00\x00\x00\x00\x01a"},
	}

	seen := map[Key][]string{}
	for _, list := range lists {
		key := KeyOf(list...)
		assert.NotContains(t, seen, key, "%q", list)
		seen[key] = list
		assert.Equal(t, key, KeyOf(list...))
	}
}

func TestTtlOf(t *testing.T) {
	tests := []struct {
		name string
		give time.Duration
		// giveAge that of the end of the range, negative when to come.
		giveAge time.Duration
		want    time.Duration
	}{
		{"seconds, open", 10 * time.Second, -time.Second, 5 * time.Second},
		{"minutes, open", time.Minute, 0, 6 * time.Second},
		{"hours, open", 3 * time.Hour, -time.Hour, time.Minute},
		{"just over", time.Minute, 30 * time.Second, 6 * time.Second},
		{"over", time.Minute, 20 * time.Minute, 2 * time.Minute},
		{"long over", time.Minute, 240 * time.Hour, time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ttlOf(_testNow.Add(-tt.giveAge),
				_testNow, FreshOf(tt.give)))
		})
	}
}

func TestFreshOfRange(t *testing.T) {
	assert.Equal(t, _minFresh, FreshOfRange(time.Minute))
	assert.Equal(t, 10*time.Second, FreshOfRange(time.Hour))
	assert.Equal(t, _maxFresh, FreshOfRange(24*time.Hour))
}

func TestRangeReadsTheLatestPartitionAgain(t *testing.T) {
	c, at := cacheAt(_testNow.Add(-time.Minute), 1<<20)
	s := &store{}

	got, err := Range(t.Context(), c, s.series("a"), minutes(-60, 0))
	require.NoError(t, err)
	assert.Equal(t, pointsOf(minutes(-60, 0)), got)
	assert.Equal(t, []histogram.Window{minutes(-60, 0)}, s.read)

	// the same range, then one a bucket later
	_, err = Range(t.Context(), c, s.series("a"), minutes(-60, 0))
	require.NoError(t, err)
	require.Len(t, s.read, 1)

	at.now = _testNow.Add(time.Second)
	got, err = Range(t.Context(), c, s.series("a"), minutes(-59, 1))
	require.NoError(t, err)
	assert.Equal(t, pointsOf(minutes(-59, 1)), got)
	require.Len(t, s.read, 2)
	assert.Equal(t, minutes(-12, 12), s.read[1])
}

func TestRangeReadsFromTheFirstMissingToTheLast(t *testing.T) {
	c, _ := cacheAt(_testNow, 1<<20)
	s := &store{}
	for _, w := range []histogram.Window{minutes(-60, -48),
		minutes(-36, -24), minutes(-12, 0)} {
		_, err := Range(t.Context(), c, s.series("a"), w)
		require.NoError(t, err)
	}
	s.read = nil

	got, err := Range(t.Context(), c, s.series("a"), minutes(-60, 0))

	require.NoError(t, err)
	assert.Equal(t, pointsOf(minutes(-60, 0)), got)
	assert.Equal(t, []histogram.Window{minutes(-48, -12)}, s.read)
}

func TestRangeSplitsLongReads(t *testing.T) {
	c, _ := cacheAt(_testNow, 1<<20)
	s := &store{}
	w := minutes(-1000, 0)

	got, err := Range(t.Context(), c, s.series("a"), w)

	require.NoError(t, err)
	assert.Equal(t, pointsOf(w), got)
	require.Len(t, s.read, 2)
	for _, read := range s.read {
		assert.LessOrEqual(t, read.Count(), histogram.MaxBuckets)
	}
}

// TestRangeKeepsToNarrowViews: a range the views of narrow buckets hold is
// not widened past them.
func TestRangeKeepsToNarrowViews(t *testing.T) {
	c, _ := cacheAt(_testNow.Add(time.Minute), 1<<20)
	s := &store{}
	oldest := -7 * 24 * 60
	w := minutes(oldest+2, oldest+14)

	series := s.series("a")
	series.Kept = 7 * 24 * time.Hour
	_, err := Range(t.Context(), c, series, w)

	require.NoError(t, err)
	assert.Equal(t, []histogram.Window{w}, s.read)
	assert.Zero(t, c.entries.size)
}

func TestRangeOfNoCache(t *testing.T) {
	s := &store{}
	for range 2 {
		got, err := Range(t.Context(), New(0), s.series("a"), minutes(-5, 0))
		require.NoError(t, err)
		assert.Equal(t, pointsOf(minutes(-5, 0)), got)
	}

	assert.Len(t, s.read, 2)
}

// TestRangeRandom: whatever was read before, the points are those of the
// window, no more.
func TestRangeRandom(t *testing.T) {
	c, at := cacheAt(_testNow, 64<<10)
	s := &store{}
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a test
	for range 5000 {
		interval := []typepb.HistogramInterval{
			_seconds, _minute, _hours}[r.IntN(3)]
		w := histogram.Window{Interval: interval}
		w.To = at.now.Truncate(w.Bucket()).
			Add(time.Duration(1-r.IntN(40)) * w.Bucket())
		w.From = w.To.Add(-time.Duration(1+r.IntN(200)) * w.Bucket())

		got, err := Range(t.Context(), c, s.series(interval.String()), w)

		require.NoError(t, err)
		require.Equal(t, pointsOf(w), got)
		at.now = at.now.Add(time.Duration(r.IntN(20)) * time.Second)
	}

	assert.LessOrEqual(t, c.entries.size, int64(64<<10))
	assert.Less(t, len(s.read), 5000)
}

func TestErrorIsNotKept(t *testing.T) {
	c, _ := cacheAt(_testNow, 1<<20)
	s := &store{err: errors.New("down")}

	_, err := Range(t.Context(), c, s.series("a"), minutes(-5, 0))
	require.ErrorIs(t, err, s.err)

	s.err = nil
	got, err := Range(t.Context(), c, s.series("a"), minutes(-5, 0))
	require.NoError(t, err)
	assert.Len(t, got, 5)
}

func answer(load func(context.Context) (string, error)) Query[string] {
	return Query[string]{Key: KeyOf("answer"), Fresh: _minFresh, Load: load,
		Size: func(s string) int64 { return int64(len(s)) }}
}

func TestAnswerExpires(t *testing.T) {
	c, at := cacheAt(_testNow, 1<<20)
	var loads int
	q := answer(func(context.Context) (string, error) {
		loads++
		return fmt.Sprint(loads), nil
	})

	for _, step := range []struct {
		after time.Duration
		want  string
	}{{0, "1"}, {_minFresh - 1, "1"}, {1, "2"}} {
		at.now = at.now.Add(step.after)
		got, err := Answer(t.Context(), c, q)
		require.NoError(t, err)
		assert.Equal(t, step.want, got)
	}
}

func TestAnswerTooLargeIsNotKept(t *testing.T) {
	c, _ := cacheAt(_testNow, _maxShare*(_entryOverhead+3))
	for _, size := range []int{4, 3} {
		_, err := Answer(t.Context(), c, answer(
			func(context.Context) (string, error) {
				return string(make([]byte, size)), nil
			}))
		require.NoError(t, err)
		assert.Equal(t, size == 3, c.entries.size > 0)
	}
}

// TestLoadsOnce: callers at once share one load, which the first one leaving
// does not cancel.
func TestLoadsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const callers = 50
		c := New(1 << 20)
		var loads atomic.Int64
		s := (&store{}).series("a")
		s.Load = func(ctx context.Context,
			w histogram.Window) ([]*point, error) {
			loads.Add(1)
			time.Sleep(time.Second)

			return pointsOf(w), ctx.Err()
		}

		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		for range callers {
			wg.Go(func() {
				got, err := Range(ctx, c, s, minutes(-30, 0))
				assert.NoError(t, err)
				assert.Len(t, got, 30)
			})
		}
		synctest.Wait()
		cancel()
		wg.Wait()

		assert.Equal(t, int64(1), loads.Load())
	})
}
