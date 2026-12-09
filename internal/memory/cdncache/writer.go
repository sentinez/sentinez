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

package cdncache

import (
	"context"
	"sync"
	"time"
)

const (
	// _maxPending bounds the bytes waiting to be written: past it a new
	// entry is dropped, the store being slower than the misses.
	_maxPending = 64 << 20
	// _putTimeout bounds one write.
	_putTimeout = 2 * time.Second
)

// write is an entry waiting to be written.
type write struct {
	key   []byte
	value []byte
	ttl   time.Duration
}

// writer writes the entries of a remote store to its backend one at a
// time, in the background, until close.
type writer struct {
	b    backend
	warn *warner

	mu      sync.Mutex
	queue   []write
	pending int

	// wake is signalled when the queue fills
	wake chan struct{}
	// ctx is cancelled by close
	ctx     context.Context
	cancel  context.CancelFunc
	stopped chan struct{}
}

func newWriter(b backend, warn *warner) *writer {
	ctx, cancel := context.WithCancel(context.Background())
	w := &writer{b: b, warn: warn, wake: make(chan struct{}, 1),
		ctx: ctx, cancel: cancel, stopped: make(chan struct{})}

	go w.run()

	return w
}

// hasRoom reports whether n more bytes may be queued.
func (w *writer) hasRoom(n int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.ctx.Err() == nil && w.pending+n <= _maxPending
}

// enqueue queues wr, or drops it when the queue is full or closed.
func (w *writer) enqueue(wr write) {
	w.mu.Lock()
	if w.ctx.Err() != nil || w.pending+len(wr.value) > _maxPending {
		w.mu.Unlock()
		return
	}

	w.queue = append(w.queue, wr)
	w.pending += len(wr.value)
	w.mu.Unlock()

	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// close stops the writer and waits for it; the queued writes are dropped.
func (w *writer) close() {
	w.cancel()
	<-w.stopped
}

func (w *writer) run() {
	defer close(w.stopped)

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.wake:
		}

		for batch := w.take(); len(batch) > 0; batch = w.take() {
			w.writeAll(batch)
		}
	}
}

// take the queued writes.
func (w *writer) take() []write {
	w.mu.Lock()
	defer w.mu.Unlock()

	batch := w.queue
	w.queue, w.pending = nil, 0

	return batch
}

// writeAll writes batch, until close.
func (w *writer) writeAll(batch []write) {
	for _, wr := range batch {
		if w.ctx.Err() != nil {
			return
		}

		ctx, cancel := context.WithTimeout(w.ctx, _putTimeout)
		err := w.b.put(ctx, wr.key, wr.value, wr.ttl)
		cancel()

		if err != nil {
			w.warn.warn(err)
		}
	}
}
