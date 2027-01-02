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

package szlog

import (
	"sync/atomic"
	"time"
)

// Throttle spaces the logs of what may happen many times a second, as what a
// flood is refused: a line per interval, not one each. The zero value is due
// at once.
type Throttle struct {
	// last unix nanos of the last time it was due
	last atomic.Int64
}

// Due reports whether every passed since it was last due, and how long it
// has been, at now. Only one of the calls made at once is told so.
func (t *Throttle) Due(now time.Time, every time.Duration,
) (time.Duration, bool) {
	at, last := now.UnixNano(), t.last.Load()
	since := time.Duration(at - last)
	if since < every || !t.last.CompareAndSwap(last, at) {
		return 0, false
	}

	return since, true
}

// Restart makes now the last time it was due, and returns how long it had
// been.
func (t *Throttle) Restart(now time.Time) time.Duration {
	at := now.UnixNano()

	return time.Duration(at - t.last.Swap(at))
}
