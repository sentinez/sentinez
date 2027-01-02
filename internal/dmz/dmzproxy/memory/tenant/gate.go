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

package tenant

import (
	"sync/atomic"
	"time"
)

// _refusalLogEvery how often, at most, what a gate refuses is logged.
const _refusalLogEvery = 10 * time.Second

// gate counts what goes through it, at most most at once; 0: no limit, and
// nothing is counted.
type gate struct {
	most int64
	in   atomic.Int64

	// refused since loggedAt, in unix nanos
	refused  atomic.Int64
	loggedAt atomic.Int64
}

// enter takes a place, which leave gives back; false when none is left.
func (g *gate) enter() bool {
	if g.most == 0 {
		return true
	}

	// counted only once let in: the refused ones take no place, not even
	// for an instant
	for n := g.in.Load(); n < g.most; n = g.in.Load() {
		if g.in.CompareAndSwap(n, n+1) {
			return true
		}
	}

	return false
}

// leave gives back the place enter took.
func (g *gate) leave() {
	if g.most != 0 {
		g.in.Add(-1)
	}
}

// refuse counts one refused, and returns how many were since the last time it
// returned some, at most once per _refusalLogEvery, 0 in between: a flood
// writes a line per interval, not one each.
func (g *gate) refuse() int64 {
	g.refused.Add(1)

	now, last := time.Now().UnixNano(), g.loggedAt.Load()
	if time.Duration(now-last) < _refusalLogEvery ||
		!g.loggedAt.CompareAndSwap(last, now) {
		return 0
	}

	return g.refused.Swap(0)
}
