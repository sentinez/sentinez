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
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/sentinez/common/szlog"
)

const (
	// _getTimeout bounds a lookup: past it the request goes upstream.
	_getTimeout = 200 * time.Millisecond
	// _warnEvery is the least time between two warnings of a store: a
	// store that is down fails every request.
	_warnEvery = time.Minute
)

// errMiss is returned by a backend for a key it does not hold.
var errMiss = errors.New("cdn cache: miss")

// backend keeps the encoded entries of a remote store.
type backend interface {
	// get the value of key, errMiss for none
	get(ctx context.Context, key []byte) ([]byte, error)
	put(ctx context.Context, key, value []byte, ttl time.Duration) error
	close(ctx context.Context) error
}

// remote is a Store on a backend: it reads on the request, and writes
// through one writer in the background, so that a miss does not wait for
// the store and the writes take one connection.
type remote struct {
	b    backend
	w    *writer
	warn *warner
	// maxValue bounds the encoded entries the backend takes; 0: none
	maxValue int
}

func newRemote(name string, b backend, maxValue int) *remote {
	warn := &warner{name: name}

	return &remote{b: b, w: newWriter(b, warn), warn: warn,
		maxValue: maxValue}
}

// Get implements Store.
func (r *remote) Get(ctx context.Context, key []byte) (*Entry, bool) {
	ctx, cancel := context.WithTimeout(ctx, _getTimeout)
	defer cancel()

	v, err := r.b.get(ctx, key)
	if err != nil {
		if !errors.Is(err, errMiss) {
			r.warn.warn(err)
		}

		return nil, false
	}

	e, err := decode(v)
	if err != nil {
		r.warn.warn(err)
		return nil, false
	}

	return e, true
}

// Set implements Store: e is encoded now, written in the background,
// unless the backend or the queue has no room for it. The tenants share the
// backend, which bounds itself.
func (r *remote) Set(_ string, key []byte, e *Entry, ttl time.Duration) {
	n := encodedSize(e)
	if r.maxValue > 0 && n > r.maxValue || !r.w.hasRoom(n) {
		return
	}

	r.w.enqueue(write{key: bytes.Clone(key), value: encode(e, n),
		ttl: ttl})
}

// Drop implements Store: the entries of the tenant expire.
func (*remote) Drop(string) {}

// Close implements Store: the writes still queued are dropped.
func (r *remote) Close(ctx context.Context) error {
	r.w.close()
	return r.b.close(ctx)
}

// warner logs the errors of a store, one per _warnEvery.
type warner struct {
	name string
	// last is the unix nano time of the last warning
	last atomic.Int64
}

func (w *warner) warn(err error) {
	now, last := time.Now().UnixNano(), w.last.Load()
	if now-last < int64(_warnEvery) || !w.last.CompareAndSwap(last, now) {
		return
	}

	szlog.Warnf("cdn cache %s: %v", w.name, err)
}
