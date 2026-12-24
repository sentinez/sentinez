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

// Package partcache keeps in memory the results of the queries of the
// analytic. Those over time are cut in partitions of as many buckets each:
// a range that moved on reads its latest partition again, not all of them.
//
// What it holds is shared by its callers: they must not change it.
package partcache

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// _minFresh and _maxFresh how long at least, and at most, a result is
	// kept while events are still added to its range.
	_minFresh = 5 * time.Second
	_maxFresh = time.Minute
	// _maxKept how long a result is kept at most: events come late.
	_maxKept = time.Hour
	// _agePart the part of the age of a range its result is kept for.
	_agePart = 10
	// _rangeParts the results of a range read while it goes by.
	_rangeParts = 360
)

// Key names a result: all that it depends on, but its time range for a
// Series, whose Key holds the width of its buckets. Results of callers who
// do not see the same events must not have the same one.
type Key [sha256.Size]byte

// KeyOf the Key of parts: another list of them has another one, whatever
// their content.
func KeyOf(parts ...string) Key {
	h := sha256.New()
	var size [8]byte
	for _, part := range parts {
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		// a hash never fails to write
		_, _ = h.Write(size[:])
		_, _ = h.Write([]byte(part))
	}

	var key Key
	h.Sum(key[:0])

	return key
}

// Cache holds results, the least recently used dropped past its size. The
// nil one holds none: every read is a load.
type Cache struct {
	entries *lru
	flight  singleflight.Group
	now     func() time.Time
}

// New returns a Cache of at most size bytes, nil when it is not positive.
func New(size int64) *Cache {
	if size <= 0 {
		return nil
	}

	return &Cache{entries: newLRU(size), now: time.Now}
}

// FreshOf how long the result of buckets of bucket is kept while the last
// one fills.
func FreshOf(bucket time.Duration) time.Duration {
	return min(max(bucket/_agePart, _minFresh), _maxFresh)
}

// FreshOfRange is FreshOf for a result over a range of span, not split in
// buckets.
func FreshOfRange(span time.Duration) time.Duration {
	return min(max(span/_rangeParts, _minFresh), _maxFresh)
}

// ttlOf how long the result of a range ending at end, read at now, is kept:
// fresh until it is over, then the longer the older it is, as fewer events
// come late.
func ttlOf(end, now time.Time, fresh time.Duration) time.Duration {
	return min(max(now.Sub(end)/_agePart, fresh), _maxKept)
}

// Query a result read whole.
type Query[T any] struct {
	Key Key
	// End that of the range read, zero when it goes on until now.
	End time.Time
	// Fresh how long the result is kept while the range is not over: see
	// FreshOf and FreshOfRange.
	Fresh time.Duration
	// Size the bytes of a result, roughly.
	Size func(T) int64
	// Load reads the result. The context of a caller who left does not
	// cancel it, as others may wait for it: it must bound its own time.
	Load func(context.Context) (T, error)
}

// Answer the result of q, loaded once for all its callers when c does not
// hold it; an error is not kept.
func Answer[T any](ctx context.Context, c *Cache, q Query[T]) (T, error) {
	if c == nil {
		return q.Load(ctx)
	}

	key := entryKey{key: q.Key}
	if value, ok := c.entries.get(key, c.now()); ok {
		if held, ok := value.(T); ok {
			return held, nil
		}
	}

	value, err, _ := c.flight.Do(key.flight(0), func() (any, error) {
		return load(ctx, c, key, q)
	})
	if err != nil {
		var zero T
		return zero, err
	}

	return as[T](value)
}

// load the result of q, kept under key.
func load[T any](ctx context.Context, c *Cache, key entryKey,
	q Query[T]) (any, error) {
	now := c.now()
	// the load before this one may have ended since the caller looked
	if value, ok := c.entries.get(key, now); ok {
		return value, nil
	}

	value, err := q.Load(context.WithoutCancel(ctx))
	if err != nil {
		return nil, err
	}

	end := q.End
	if end.IsZero() {
		end = now
	}
	c.entries.set(&entry{key: key, value: value, size: q.Size(value),
		expires: now.Add(ttlOf(end, now, q.Fresh))}, now)

	return value, nil
}

// as value, a T: another type under its key is a bug of the caller.
func as[T any](value any) (T, error) {
	typed, ok := value.(T)
	if !ok {
		return typed, fmt.Errorf("partcache: %T held, want %T", value, typed)
	}

	return typed, nil
}
