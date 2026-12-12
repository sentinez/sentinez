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

package szlimiter

import (
	"sync/atomic"
	"time"
)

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

// window the sliding window counter of SlidingWindow, without a lock:
// the requests of the current window are counted with a compare and
// swap, and the state is swapped once per window.
type window struct {
	state atomic.Pointer[windowState]
	size  time.Duration
	limit int64
}

func newWindow(size time.Duration, limit int64) *window {
	w := &window{size: size, limit: limit}
	w.state.Store(&windowState{})

	return w
}

// count the requests of the current window.
func (w *window) count() int64 {
	return w.state.Load().curr.Load()
}

// allowN counts n requests at now unless, with the previous window
// weighted by its share of the sliding window, they exceed the limit.
func (w *window) allowN(now time.Time, n int64) bool {
	s := w.at(now)

	elapsed := now.UnixNano() - s.start
	weight := float64(int64(w.size)-elapsed) / float64(w.size)
	prev := int64(weight * float64(s.prev))

	for {
		c := s.curr.Load()
		if prev+c+n > w.limit {
			return false
		}

		if s.curr.CompareAndSwap(c, c+n) {
			return true
		}
	}
}

// at the state of the window of now, moved on first when now is past it:
// the previous window inherits the count of the current one if it is
// the one just before.
func (w *window) at(now time.Time) *windowState {
	start := now.Truncate(w.size).UnixNano()
	for {
		s := w.state.Load()
		diff := (start - s.start) / int64(w.size)
		if diff < 1 {
			return s
		}

		next := &windowState{start: start}
		if diff == 1 {
			next.prev = s.curr.Load()
		}

		if w.state.CompareAndSwap(s, next) {
			return next
		}
	}
}
