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

package dmzproxy

import (
	"sync/atomic"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
)

// _refusalLogEvery how often, at most, the refused handshakes are logged.
const _refusalLogEvery = 10 * time.Second

// What the logs call the clients of refusals.
const (
	_blockedClients = "blocked clients"
	// _classicalClients those without a post-quantum key exchange
	_classicalClients = "classical clients (no post-quantum key exchange)"
)

// refusals counts the handshakes refused to clients of a kind, by
// namespace, and logs the counts at most once per _refusalLogEvery: a
// flood of blocked clients writes a line per namespace per interval, not
// one per connection. The handshake that finds the interval over logs,
// so no goroutine runs.
type refusals struct {
	// clients what the logs call them
	clients string
	counts  *szsync.Map[string, *atomic.Int64]
	// lastLog unix nanos of the last log
	lastLog atomic.Int64
	now     func() time.Time
	logf    func(format string, args ...any)
}

func newRefusals(clients string) *refusals {
	r := &refusals{
		clients: clients,
		counts:  szsync.NewMap[string, *atomic.Int64](),
		now:     time.Now,
		logf:    szlog.Infof,
	}
	r.lastLog.Store(r.now().UnixNano())

	return r
}

// add counts a handshake refused in namespace ns, and logs the counts if
// the last log is older than _refusalLogEvery.
func (r *refusals) add(ns string) {
	if r == nil {
		return
	}

	r.counter(ns).Add(1)

	now := r.now().UnixNano()
	last := r.lastLog.Load()
	if time.Duration(now-last) < _refusalLogEvery ||
		!r.lastLog.CompareAndSwap(last, now) {
		return
	}

	r.flush(time.Duration(now - last))
}

// close logs the refusals not logged yet.
func (r *refusals) close() {
	if r == nil {
		return
	}

	now := r.now().UnixNano()
	r.flush(time.Duration(now - r.lastLog.Swap(now)))
}

// counter the count of namespace ns, created if missing.
func (r *refusals) counter(ns string) *atomic.Int64 {
	if c, ok := r.counts.Load(ns); ok {
		return c
	}

	created := &atomic.Int64{}
	if c, loaded := r.counts.LoadOrStore(ns, created); loaded {
		return c
	}

	return created
}

// flush logs and resets the counts, those of the last since.
func (r *refusals) flush(since time.Duration) {
	r.counts.Range(func(ns string, c *atomic.Int64) bool {
		if n := c.Swap(0); n > 0 {
			r.logf("edge: refused %d handshakes of %s of %q in %s",
				n, r.clients, ns, since.Round(time.Second))
		}

		return true
	})
}
