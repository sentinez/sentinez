// Copyright 2025 Sentinéz Labs.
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

package szlimiter

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sentinez/pkg/szsync"
)

// DefaultMaxRecords is the number of keys a RateLimiter tracks at most,
// unless WithMaxRecords says otherwise.
const DefaultMaxRecords = 1 << 20

// _minSweepInterval bounds how often the records are swept, so that a
// full limiter does not sweep on every new key.
const _minSweepInterval = time.Second

// Option configures a RateLimiter.
type Option interface {
	apply(*options)
}

type options struct {
	maxRecords int64
}

type maxRecordsOption int64

func (o maxRecordsOption) apply(opts *options) {
	opts.maxRecords = int64(o)
}

// WithMaxRecords sets the number of keys tracked at most. Once reached,
// and the idle keys swept, the new keys are counted together, as one.
func WithMaxRecords(n int64) Option {
	return maxRecordsOption(n)
}

// RateLimiter limits the requests of each key with a sliding window: a key
// over the limit is rejected for timeout. A key idle for two windows (and
// no longer blocked) is forgotten, at the next sweep, which a request runs
// at most once per two windows.
type RateLimiter struct {
	records *szsync.Map[string, *record]
	// overflow counts the keys met while records is full
	overflow *record

	count     atomic.Int64
	lastSweep atomic.Int64 // unix millis
	sweeping  atomic.Bool

	windowSize time.Duration
	limit      int64
	timeout    time.Duration
	maxRecords int64
}

// record is the per-key state, so that one key exceeding the limit does
// not block the others.
type record struct {
	mu           sync.Mutex
	window       *SlidingWindow
	blockedUntil int64 // unix millis
	lastSeen     int64 // unix millis
	// removed is set once swept: the key is counted on a new record
	removed bool
}

func NewRateLimiter(timeout time.Duration, windowSize time.Duration,
	limit int64, opts ...Option) *RateLimiter {
	o := options{maxRecords: DefaultMaxRecords}
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &RateLimiter{
		records:    szsync.NewMap[string, *record](),
		overflow:   newRecord(windowSize, limit),
		windowSize: windowSize,
		limit:      limit,
		timeout:    timeout,
		maxRecords: o.maxRecords,
	}
}

// Allow counts a request of key and reports whether it is under the
// limit. key may be the bytes of a buffer reused after the call: it is
// copied when kept.
func (r *RateLimiter) Allow(key string) bool {
	if r == nil {
		return true
	}

	return r.AllowN(key, time.Now(), 1)
}

// AllowN counts n requests of key at now and reports whether they are
// under the limit. A rejected key stays rejected for the timeout, from
// its first rejection.
func (r *RateLimiter) AllowN(key string, now time.Time, n int64) bool {
	if r == nil {
		return true
	}

	nowMillis := now.UnixMilli()
	r.sweepEvery(nowMillis, r.idle())

	for {
		allowed, live := r.load(key, nowMillis).allowN(now, n, r.timeout)
		// a record swept meanwhile is not counted: count on its successor
		if live {
			return allowed
		}
	}
}

// Count returns the requests of key in the current window.
func (r *RateLimiter) Count(key string) int64 {
	if r == nil {
		return 0
	}

	rec, ok := r.records.Load(key)
	if !ok {
		return 0
	}

	return rec.window.Count()
}

// Len returns the number of keys tracked.
func (r *RateLimiter) Len() int64 {
	if r == nil {
		return 0
	}

	return r.count.Load()
}

func (r *RateLimiter) Size() time.Duration {
	if r == nil {
		return 0
	}

	return r.windowSize
}

func (r *RateLimiter) Limit() int64 {
	if r == nil {
		return 0
	}

	return r.limit
}

func (r *RateLimiter) Timeout() time.Duration {
	if r == nil {
		return 0
	}

	return r.timeout
}

// load returns the record of key, created if missing, or the overflow
// record once the limiter is full.
func (r *RateLimiter) load(key string, nowMillis int64) *record {
	if rec, ok := r.records.Load(key); ok {
		return rec
	}

	if r.count.Load() >= r.maxRecords {
		r.sweepEvery(nowMillis, _minSweepInterval)
		if r.count.Load() >= r.maxRecords {
			return r.overflow
		}
	}

	// key may alias a buffer of the caller (see Allow)
	rec, loaded := r.records.LoadOrStore(strings.Clone(key),
		newRecord(r.windowSize, r.limit))
	if !loaded {
		r.count.Add(1)
	}

	return rec
}

// idle is how long a key goes unseen before it is forgotten: after two
// windows, its sliding window counts nothing.
func (r *RateLimiter) idle() time.Duration {
	return max(2*r.windowSize, _minSweepInterval)
}

// sweepEvery removes the idle records, unless a sweep ran less than
// interval ago or is running.
func (r *RateLimiter) sweepEvery(nowMillis int64, interval time.Duration) {
	last := r.lastSweep.Load()
	if nowMillis-last < interval.Milliseconds() {
		return
	}

	if !r.sweeping.CompareAndSwap(false, true) {
		return
	}
	defer r.sweeping.Store(false)

	r.lastSweep.Store(nowMillis)
	idleMillis := r.idle().Milliseconds()
	r.records.Range(func(key string, rec *record) bool {
		if rec.expire(nowMillis, idleMillis) {
			r.records.Delete(key)
			r.count.Add(-1)
		}

		return true
	})
}

func newRecord(windowSize time.Duration, limit int64) *record {
	return &record{window: NewSlidingWindow(windowSize, limit)}
}

// allowN counts n requests at now. live is false if the record was swept,
// in which case nothing is counted.
func (rec *record) allowN(now time.Time, n int64,
	timeout time.Duration) (allowed, live bool) {
	rec.mu.Lock()
	defer rec.mu.Unlock()

	if rec.removed {
		return false, false
	}

	nowMillis := now.UnixMilli()
	rec.lastSeen = max(rec.lastSeen, nowMillis)
	if nowMillis < rec.blockedUntil {
		return false, true
	}

	if !rec.window.AllowN(now, n) {
		rec.blockedUntil = nowMillis + timeout.Milliseconds()
		return false, true
	}

	return true, true
}

// expire marks the record removed if it went unseen for idleMillis and is
// no longer blocked.
func (rec *record) expire(nowMillis, idleMillis int64) bool {
	rec.mu.Lock()
	defer rec.mu.Unlock()

	if nowMillis-rec.lastSeen < idleMillis || nowMillis < rec.blockedUntil {
		return false
	}

	rec.removed = true
	return true
}
