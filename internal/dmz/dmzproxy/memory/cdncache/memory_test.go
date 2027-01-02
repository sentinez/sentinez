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
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// entry an entry of a body of n bytes, with one header.
func entry(n int) *Entry {
	return &Entry{
		StatusCode: 200,
		Headers:    map[string][][]byte{"Etag": {[]byte("v1")}},
		Body:       make([]byte, n),
	}
}

// TestMemoryCopiesTheEntry the entry set is of a response whose buffers are
// used again, the one of the header names too (Hertz).
func TestMemoryCopiesTheEntry(t *testing.T) {
	m := NewMemory(1 << 20)
	e, name := entry(4), []byte("Etag")
	e.Headers = map[string][][]byte{bytesconv.B2s(name): e.Headers["Etag"]}
	m.Set([]byte("k"), e, time.Minute)

	e.Body[0], e.Headers["Etag"][0][0] = 'x', 'x'
	copy(name, "X-Id")

	got, ok := m.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Equal(t, entry(4), got)
}

func TestMemoryExpires(t *testing.T) {
	m := NewMemory(1 << 20)
	m.Set([]byte("k"), entry(4), -time.Second)

	_, ok := m.Get(context.Background(), []byte("k"))
	assert.False(t, ok)
}

func TestMemorySkipsAnEntryLargerThanAShard(t *testing.T) {
	m := NewMemory(_shards * 1024)
	m.Set([]byte("k"), entry(1024), time.Minute)

	_, ok := m.Get(context.Background(), []byte("k"))
	assert.False(t, ok)
}

// TestMemoryStaysWithinItsSize fills a Memory far past its size: it
// holds no more than its size, and keeps the last entries.
func TestMemoryStaysWithinItsSize(t *testing.T) {
	const size = 1 << 20

	m := NewMemory(size)
	for i := range 1000 {
		m.Set(fmt.Appendf(nil, "k%d", i), entry(4<<10), time.Minute)
	}

	var held int64
	for i := range m.shards {
		held += m.shards[i].size
		assert.LessOrEqual(t, m.shards[i].size, m.shards[i].max)
	}

	assert.LessOrEqual(t, held, int64(size))

	_, ok := m.Get(context.Background(), []byte("k999"))
	assert.True(t, ok)
	_, ok = m.Get(context.Background(), []byte("k0"))
	assert.False(t, ok)
}

// TestMemoryEvictsTheLeastRecentlyUsed reads the first entry of a full
// shard: the second one is evicted in its place.
func TestMemoryEvictsTheLeastRecentlyUsed(t *testing.T) {
	var s shard
	s.init(3 * (_entryOverhead + 100))

	set := func(k string) {
		e := entry(100 - 1 - len("Etag") - 2)
		s.set(&item{key: k, entry: e, expires: time.Now().Add(time.Minute),
			size: int64(len(k)) + entrySize(e)})
	}

	for _, k := range []string{"a", "b", "c"} {
		set(k)
	}

	_, ok := s.get([]byte("a"), time.Now())
	require.True(t, ok)

	set("d")

	_, ok = s.get([]byte("b"), time.Now())
	assert.False(t, ok, "b, the least recently used, is evicted")

	for _, k := range []string{"a", "c", "d"} {
		_, ok = s.get([]byte(k), time.Now())
		assert.True(t, ok, k)
	}
}

func TestMemoryReplacesAnEntry(t *testing.T) {
	m := NewMemory(1 << 20)
	m.Set([]byte("k"), entry(10), time.Minute)
	m.Set([]byte("k"), entry(20), time.Minute)

	got, ok := m.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Len(t, got.Body, 20)

	s := m.shard([]byte("k"))
	assert.Equal(t, int64(1)+entrySize(entry(20)), s.size)
}
