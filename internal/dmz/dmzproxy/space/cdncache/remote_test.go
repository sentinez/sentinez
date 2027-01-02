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
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mapBackend a backend in a map, failing every call with err if set.
type mapBackend struct {
	mu     sync.Mutex
	values map[string][]byte
	ttls   map[string]time.Duration
	err    error
	// block, if set, holds the puts until closed or their context is
	// done; entered is signalled as one is held
	block   chan struct{}
	entered chan struct{}
}

func newMapBackend() *mapBackend {
	return &mapBackend{values: map[string][]byte{},
		ttls: map[string]time.Duration{}}
}

func (b *mapBackend) get(_ context.Context, key []byte) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.err != nil {
		return nil, b.err
	}

	v, ok := b.values[string(key)]
	if !ok {
		return nil, errMiss
	}

	return v, nil
}

func (b *mapBackend) put(ctx context.Context, key, value []byte,
	ttl time.Duration) error {
	if b.block != nil {
		// a write after the first finds entered full: it waits for close
		// too, instead of on entered
		select {
		case b.entered <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}

		select {
		case <-b.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.err != nil {
		return b.err
	}

	b.values[string(key)], b.ttls[string(key)] = value, ttl

	return nil
}

// blockedBackend a mapBackend holding its puts.
func blockedBackend() *mapBackend {
	b := newMapBackend()
	b.block, b.entered = make(chan struct{}), make(chan struct{}, 1)

	return b
}

func (*mapBackend) close(context.Context) error { return nil }

func (b *mapBackend) len() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.values)
}

func TestRemoteWritesInTheBackground(t *testing.T) {
	b := newMapBackend()
	r := newRemote("test", b, 0)
	t.Cleanup(func() { _ = r.Close(context.Background()) })

	r.Set("tnt_1", []byte("k"), entry(8), time.Minute)

	require.Eventually(t, func() bool { return b.len() == 1 },
		time.Second, time.Millisecond)

	got, ok := r.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Equal(t, entry(8), got)
	assert.Equal(t, time.Minute, b.ttls["k"])
}

func TestRemoteGetMisses(t *testing.T) {
	tests := []struct {
		name    string
		giveErr error
		giveVal []byte
	}{
		{"absent", nil, nil},
		{"failing store", errors.New("down"), nil},
		{"corrupt entry", nil, []byte{0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newMapBackend()
			b.err = tt.giveErr
			if tt.giveVal != nil {
				b.values["k"] = tt.giveVal
			}

			r := newRemote("test", b, 0)
			t.Cleanup(func() { _ = r.Close(context.Background()) })

			_, ok := r.Get(context.Background(), []byte("k"))
			assert.False(t, ok)
		})
	}
}

// TestRemoteDropsPastMaxPending holds the writer on a first write: the
// entries queued behind it are kept up to _maxPending bytes.
func TestRemoteDropsPastMaxPending(t *testing.T) {
	b := blockedBackend()
	r := newRemote("test", b, 0)

	r.Set("tnt_1", []byte("first"), entry(1), time.Minute)
	<-b.entered

	const body = 1 << 20
	for range _maxPending/body + 4 {
		r.Set("tnt_1", []byte("k"), entry(body), time.Minute)
	}

	r.w.mu.Lock()
	queued, pending := len(r.w.queue), r.w.pending
	r.w.mu.Unlock()

	assert.Less(t, queued, _maxPending/body+4)
	assert.LessOrEqual(t, pending, _maxPending)

	close(b.block)
	require.NoError(t, r.Close(context.Background()))
}

// TestRemoteCloseStopsAHeldWrite closes a store whose write never ends:
// Close returns, dropping it.
func TestRemoteCloseStopsAHeldWrite(t *testing.T) {
	b := blockedBackend()
	r := newRemote("test", b, 0)

	r.Set("tnt_1", []byte("k"), entry(1), time.Minute)
	<-b.entered
	require.NoError(t, r.Close(context.Background()))

	assert.Zero(t, b.len())

	r.Set("tnt_1", []byte("k"), entry(1), time.Minute)
	assert.Empty(t, r.w.queue, "a closed store queues nothing")
}

func TestRemoteSkipsAnEntryOverMaxValue(t *testing.T) {
	b := newMapBackend()
	r := newRemote("test", b, 1024)

	r.Set("tnt_1", []byte("big"), entry(1024), time.Minute)
	r.Set("tnt_1", []byte("small"), entry(8), time.Minute)
	require.Eventually(t, func() bool { return b.len() == 1 },
		time.Second, time.Millisecond)
	require.NoError(t, r.Close(context.Background()))

	_, ok := b.values["big"]
	assert.False(t, ok)
}
