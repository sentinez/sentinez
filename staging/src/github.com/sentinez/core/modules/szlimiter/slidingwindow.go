// Copyright 2025 Duc-Hung Ho.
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

// Here is a summary of the requirements for the system:
// - Accurately limit excessive requests.
// - Low latency. The rate limiter should not slow down HTTP response time.
// - Use as little memory as possible.
// - Distributed rate limiting. The rate limiter can be shared across
//   multiple servers or processes.
// - Exception handling. Show clear exceptions to users when their requests
//   are throttled.
// - High fault tolerance. If there are any problems with the rate limiter
//   (for example, a cache server goes offline), it does not affect the
//   entire system.
//
// We implement base on sliding window counter algorithm
// Pros
// - It smooths out spikes in traffic because the rate is based on the average
//   rate of the previous window.
// - Memory efficient.
//
// Cons
// - It only works for not-so-strict look back window. It is an approximation
//   of the actual rate because it assumes requests in the previous window
//   are evenly distributed. However, this problem may not be as bad as
//	 it seems. According to experiments done by Cloudflare [10], only 0.003%
//   of requests are wrongly allowed or rate limited among 400 million requests
//
// ref:
// https://bytebytego.com/courses/system-design-interview/design-a-rate-limiter

package szlimiter

import (
	"sync/atomic"
	"time"
)

type Limiter interface {
	Size() time.Duration
	Limit() int64
	SetLimit(limit int64)

	Count() int64

	Allow() bool
	AllowN(now time.Time, n int64) bool
}

var _ Limiter = (*SlidingWindow)(nil)

func NewSlidingWindow(size time.Duration, limit int64) *SlidingWindow {
	sw := &SlidingWindow{size: size}
	sw.limit.Store(limit)
	sw.state.Store(&windowState{})

	return sw
}

// SlidingWindow counts the requests of a sliding window without a lock:
// the requests of the current window are counted with a compare and
// swap, and the state is swapped once per window. It is safe for
// concurrent use.
type SlidingWindow struct {
	size  time.Duration
	limit atomic.Int64
	state atomic.Pointer[windowState]
}

// windowState the counts of a sliding window during one window. It is
// replaced, not changed, when the window moves on: a request counts on
// the state it read, and a state moved past counts nothing more.
type windowState struct {
	// start of the current window, unix nanos of now.Truncate(size)
	start int64
	// prev the count of the previous window when this one started
	prev int64
	curr atomic.Int64
}

// Count the requests of the current window.
func (sw *SlidingWindow) Count() int64 {
	return sw.state.Load().curr.Load()
}

func (sw *SlidingWindow) Size() time.Duration {
	return sw.size
}

func (sw *SlidingWindow) Limit() int64 {
	return sw.limit.Load()
}

func (sw *SlidingWindow) SetLimit(limit int64) {
	sw.limit.Store(limit)
}

func (sw *SlidingWindow) Allow() bool {
	return sw.AllowN(time.Now(), 1)
}

// AllowN counts n requests at now unless, with the previous window
// weighted by its share of the sliding window, they exceed the limit.
func (sw *SlidingWindow) AllowN(now time.Time, n int64) bool {
	if sw == nil {
		return true
	}

	s := sw.at(now)

	elapsed := now.UnixNano() - s.start
	weight := float64(int64(sw.size)-elapsed) / float64(sw.size)
	prev := int64(weight * float64(s.prev))
	limit := sw.limit.Load()

	for {
		c := s.curr.Load()
		if prev+c+n > limit {
			return false
		}

		if s.curr.CompareAndSwap(c, c+n) {
			return true
		}
	}
}

// at the state of the window of now, moved on first when now is past it:
// the previous window inherits the count of the current one if it is
// the one just before. The count inherited is a snapshot: a request
// counting on the old state meanwhile is not carried over.
func (sw *SlidingWindow) at(now time.Time) *windowState {
	start := now.Truncate(sw.size).UnixNano()
	for {
		s := sw.state.Load()
		diff := (start - s.start) / int64(sw.size)
		if diff < 1 {
			return s
		}

		next := &windowState{start: start}
		if diff == 1 {
			next.prev = s.curr.Load()
		}

		if sw.state.CompareAndSwap(s, next) {
			return next
		}
	}
}
