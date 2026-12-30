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
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
)

const (
	// _partBuckets the buckets of every partition.
	_partBuckets = 12
	// _maxRun the partitions loaded by one query, no more buckets than one
	// reads.
	_maxRun = histogram.MaxBuckets / _partBuckets
)

// Series a result over time, whose points each depend on the events of
// their bucket only.
type Series[T any] struct {
	Key Key
	// Kept how long the views of the buckets are kept, as long as the
	// events when 0: an older range is read from the events.
	Kept time.Duration
	// Time the start of the bucket of a point.
	Time func(*T) time.Time
	// Size the bytes of a point, roughly.
	Size func(*T) int64
	// Load reads the points of the buckets of a window; those of a bucket
	// without event may be left out. See Query.Load for its context.
	Load func(context.Context, histogram.Window) ([]*T, error)
}

// parts the partitions a window is in: n of them, of width each, from start.
type parts struct {
	start time.Time
	width time.Duration
	n     int
}

// partsOf the partitions of w, which has buckets: they start at the same
// times whatever the window.
func partsOf(w histogram.Window) parts {
	width := _partBuckets * w.Bucket()
	start := w.From.Truncate(width)

	return parts{start: start, width: width,
		n: int((w.To.Sub(start) + width - 1) / width)}
}

// at the start of the partition i.
func (p parts) at(i int) time.Time {
	return p.start.Add(time.Duration(i) * p.width)
}

// of the partition holding t, false when it is in none.
func (p parts) of(t time.Time) (int, bool) {
	if t.Before(p.start) {
		return 0, false
	}
	i := int(t.Sub(p.start) / p.width)

	return i, i < p.n
}

// slice the n partitions from i on.
func (p parts) slice(i, n int) parts {
	return parts{start: p.at(i), width: p.width, n: n}
}

// Range the points of s in the buckets of w, oldest partition first: the
// partitions c does not hold are read by one query, from the first missing
// to the last, or a few when they are more than it can read.
func Range[T any](ctx context.Context, c *Cache, s Series[T],
	w histogram.Window) ([]*T, error) {
	if c == nil || w.Count() <= 0 {
		return s.Load(ctx, w)
	}

	p, now := partsOf(w), c.now()
	if outlives(p, w, s.Kept, now) {
		return s.Load(ctx, w)
	}

	held, first, last := lookup(c, s, p, now)
	for i := first; i <= last; i += _maxRun {
		n := min(_maxRun, last-i+1)
		loaded, err := loadRun(ctx, c, s, w, p.slice(i, n))
		if err != nil {
			return nil, err
		}
		copy(held[i:], loaded)
	}

	return within(held, s.Time, w), nil
}

// outlives whether the partitions of w start before its views, kept for kept,
// but w does not: they would be read from the events.
func outlives(p parts, w histogram.Window, kept time.Duration,
	now time.Time) bool {
	oldest := now.Add(-kept)

	return kept > 0 && p.start.Before(oldest) && !w.From.Before(oldest)
}

// lookup the partitions of p that c holds, and the first and last it does
// not: the last is before the first when it holds them all.
func lookup[T any](c *Cache, s Series[T], p parts, now time.Time,
) (held [][]*T, first, last int) {
	held = make([][]*T, p.n)
	first, last = p.n, -1
	for i := range held {
		value, ok := c.entries.get(partKey(s.Key, p.at(i)), now)
		if ok {
			held[i], ok = value.([]*T)
		}
		if !ok {
			first, last = min(first, i), i
		}
	}

	return held, first, last
}

// loadRun the partitions of p, read at once for all their callers and kept.
func loadRun[T any](ctx context.Context, c *Cache, s Series[T],
	w histogram.Window, p parts) ([][]*T, error) {
	key := partKey(s.Key, p.start).flight(p.n)
	value, err, _ := c.flight.Do(key, func() (any, error) {
		now := c.now()
		// the load before this one may have ended since the caller looked
		if held, first, last := lookup(c, s, p, now); last < first {
			return held, nil
		}

		points, err := s.Load(context.WithoutCancel(ctx), histogram.Window{
			Interval: w.Interval, From: p.start, To: p.at(p.n)})
		if err != nil {
			return nil, err
		}

		split := splitOf(points, s.Time, p)
		keep(c, s, split, p, FreshOf(w.Bucket()), now)

		return split, nil
	})
	if err != nil {
		return nil, err
	}

	return as[[][]*T](value)
}

// keep split, the points of the partitions of p read at now, none included.
func keep[T any](c *Cache, s Series[T], split [][]*T, p parts,
	fresh time.Duration, now time.Time) {
	for i, points := range split {
		var size int64
		for _, point := range points {
			size += s.Size(point)
		}

		c.entries.set(&entry{key: partKey(s.Key, p.at(i)), value: points,
			size: size, expires: now.Add(ttlOf(p.at(i+1), now, fresh))}, now)
	}
}

// splitOf points by the partition of p they are in, one in none left out.
func splitOf[T any](points []*T, timeOf func(*T) time.Time,
	p parts) [][]*T {
	split := make([][]*T, p.n)
	for _, point := range points {
		if i, ok := p.of(timeOf(point)); ok {
			split[i] = append(split[i], point)
		}
	}

	return split
}

// within the points of held in w: its first and last partitions go beyond.
func within[T any](held [][]*T, timeOf func(*T) time.Time,
	w histogram.Window) []*T {
	var points []*T
	for _, part := range held {
		for _, point := range part {
			t := timeOf(point)
			if !t.Before(w.From) && t.Before(w.To) {
				points = append(points, point)
			}
		}
	}

	return points
}

// partKey the key of the partition of key starting at start.
func partKey(key Key, start time.Time) entryKey {
	return entryKey{key: key, start: start.UnixMilli()}
}
