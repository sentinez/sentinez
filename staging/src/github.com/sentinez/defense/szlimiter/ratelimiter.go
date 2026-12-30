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
	"sync/atomic"
	"time"

	"github.com/sentinez/common/szsync"
)

// DefaultMaxRecords is the number of keys a RateLimiter tracks at most,
// unless WithMaxRecords says otherwise.
const DefaultMaxRecords = 1 << 20

// _minSweepInterval bounds how often the records are swept, so that a
// full limiter does not sweep on every new key.
const _minSweepInterval = time.Second

// _overflowShards the records the keys met while the limiter is full are
// counted on, picked by a hash of the key: a full limiter does not funnel
// every new client into one record.
const _overflowShards = 16

// Option configures a RateLimiter.
type Option interface {
	apply(*options)
}

type options struct {
	maxRecords int64
	onBlock    func(key string, until time.Time)
}

type maxRecordsOption int64

func (o maxRecordsOption) apply(opts *options) {
	opts.maxRecords = int64(o)
}

// WithMaxRecords sets the number of keys tracked at most. Once reached,
// and the idle keys swept, the new keys are counted together, by shards
// of a hash of the key.
func WithMaxRecords(n int64) Option {
	return maxRecordsOption(n)
}

type onBlockOption func(key string, until time.Time)

func (o onBlockOption) apply(opts *options) {
	opts.onBlock = o
}

// WithOnBlock calls f each time a key starts to be rejected, once per
// timeout, with a copy of the key f may keep. It is not called for the
// keys counted together once the limiter is full.
func WithOnBlock(f func(key string, until time.Time)) Option {
	return onBlockOption(f)
}

// RateLimiter limits the requests of each key with a sliding window: a key
// over the limit is rejected for timeout. A key idle for two windows (and
// no longer blocked) is forgotten, at the next sweep, which a request runs
// at most once per two windows. A request takes no lock.
type RateLimiter struct {
	records *szsync.Map[string, *record]
	// overflow counts the keys met while records is full
	overflow [_overflowShards]*record
	onBlock  func(key string, until time.Time)

	count     atomic.Int64
	lastSweep atomic.Int64 // unix millis
	sweeping  atomic.Bool

	windowSize time.Duration
	limit      int64
	timeout    time.Duration
	maxRecords int64
}

// verdict what a record says of a request.
type verdict int

const (
	_allowed verdict = iota + 1
	_rejected
	// _blocked rejected, and the key starts to be blocked
	_blocked
	// _removed the record was swept: nothing is counted
	_removed
)

// record is the per-key state, so that one key exceeding the limit does
// not block the others.
type record struct {
	window       *SlidingWindow
	blockedUntil atomic.Int64 // unix millis
	lastSeen     atomic.Int64 // unix millis
	// removed is set once swept: the key is counted on a new record
	removed atomic.Bool
	// overflow the record counts the keys met while the limiter is full
	overflow bool
}

func NewRateLimiter(timeout time.Duration, windowSize time.Duration,
	limit int64, opts ...Option) *RateLimiter {
	o := options{maxRecords: DefaultMaxRecords}
	for _, opt := range opts {
		opt.apply(&o)
	}

	r := &RateLimiter{
		records:    szsync.NewMap[string, *record](),
		onBlock:    o.onBlock,
		windowSize: windowSize,
		limit:      limit,
		timeout:    timeout,
		maxRecords: o.maxRecords,
	}
	for i := range r.overflow {
		r.overflow[i] = newRecord(windowSize, limit)
		r.overflow[i].overflow = true
	}

	return r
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
		rec := r.load(key, nowMillis)
		switch rec.allowN(now, nowMillis, n, r.timeout) {
		case _allowed:
			return true
		case _rejected:
			return false
		case _blocked:
			r.blocked(key, rec)
			return false
		case _removed:
			// a record swept meanwhile is not counted: count on its
			// successor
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

// load returns the record of key, created if missing, or an overflow
// record once the limiter is full.
func (r *RateLimiter) load(key string, nowMillis int64) *record {
	if rec, ok := r.records.Load(key); ok {
		return rec
	}

	if r.count.Load() >= r.maxRecords {
		r.sweepEvery(nowMillis, _minSweepInterval)
		if r.count.Load() >= r.maxRecords {
			return r.overflow[overflowShard(key)]
		}
	}

	// key may alias a buffer of the caller (see Allow)
	created := newRecord(r.windowSize, r.limit)
	if rec, loaded := r.records.LoadOrStore(strings.Clone(key),
		created); loaded {
		return rec
	}

	r.count.Add(1)

	return created
}

// blocked tells onBlock that key, counted on rec, starts to be blocked.
func (r *RateLimiter) blocked(key string, rec *record) {
	if r.onBlock == nil || rec.overflow {
		return
	}

	// key may alias a buffer of the caller (see Allow)
	r.onBlock(strings.Clone(key),
		time.UnixMilli(rec.blockedUntil.Load()))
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

// overflowShard the overflow record of key: FNV-1a, which needs no seed,
// so that the shard of a key is the same in every process.
func overflowShard(key string) int {
	h := uint32(2166136261)
	for i := range len(key) {
		h ^= uint32(key[i])
		h *= 16777619
	}

	return int(h % _overflowShards)
}

func newRecord(windowSize time.Duration, limit int64) *record {
	return &record{window: NewSlidingWindow(windowSize, limit)}
}

// allowN counts n requests at now. Nothing is counted if the record was
// swept (_removed) or the key is blocked.
func (rec *record) allowN(now time.Time, nowMillis, n int64,
	timeout time.Duration) verdict {
	// seen before removed is read, as expire sets removed before it
	// reads lastSeen again: one of the two sees the other
	rec.see(nowMillis)
	if rec.removed.Load() {
		return _removed
	}

	if nowMillis < rec.blockedUntil.Load() {
		return _rejected
	}

	if rec.window.AllowN(now, n) {
		return _allowed
	}

	if rec.block(nowMillis, timeout.Milliseconds()) {
		return _blocked
	}

	return _rejected
}

// see moves lastSeen to nowMillis, if later: a hot key writes it once per
// millisecond, not once per request.
func (rec *record) see(nowMillis int64) {
	for {
		seen := rec.lastSeen.Load()
		if nowMillis <= seen ||
			rec.lastSeen.CompareAndSwap(seen, nowMillis) {
			return
		}
	}
}

// block blocks the key for timeoutMillis from nowMillis, unless a request
// blocked it meanwhile: a block runs from the first rejection. It reports
// whether it blocked.
func (rec *record) block(nowMillis, timeoutMillis int64) bool {
	for {
		until := rec.blockedUntil.Load()
		if nowMillis < until {
			return false
		}

		if rec.blockedUntil.CompareAndSwap(until,
			nowMillis+timeoutMillis) {
			return true
		}
	}
}

// expire marks the record removed if it went unseen for idleMillis and is
// no longer blocked.
func (rec *record) expire(nowMillis, idleMillis int64) bool {
	if !rec.expired(nowMillis, idleMillis) {
		return false
	}

	rec.removed.Store(true)
	// a request seen meanwhile may have missed removed: keep the record
	if !rec.expired(nowMillis, idleMillis) {
		rec.removed.Store(false)
		return false
	}

	return true
}

func (rec *record) expired(nowMillis, idleMillis int64) bool {
	return nowMillis-rec.lastSeen.Load() >= idleMillis &&
		nowMillis >= rec.blockedUntil.Load()
}
