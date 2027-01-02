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
	m := NewMemory(1<<20, _wholeShare)
	e, name := entry(4), []byte("Etag")
	e.Headers = map[string][][]byte{bytesconv.B2s(name): e.Headers["Etag"]}
	m.Set("tnt_1", []byte("k"), e, time.Minute)

	e.Body[0], e.Headers["Etag"][0][0] = 'x', 'x'
	copy(name, "X-Id")

	got, ok := m.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Equal(t, entry(4), got)
}

func TestMemoryExpires(t *testing.T) {
	m := NewMemory(1<<20, _wholeShare)
	m.Set("tnt_1", []byte("k"), entry(4), -time.Second)

	_, ok := m.Get(context.Background(), []byte("k"))
	assert.False(t, ok)
}

func TestMemorySkipsAnEntryLargerThanAShard(t *testing.T) {
	m := NewMemory(_shards*1024, _wholeShare)
	m.Set("tnt_1", []byte("k"), entry(1024), time.Minute)

	_, ok := m.Get(context.Background(), []byte("k"))
	assert.False(t, ok)
}

// TestMemoryStaysWithinItsSize fills a Memory far past its size: it
// holds no more than its size, and keeps the last entries.
func TestMemoryStaysWithinItsSize(t *testing.T) {
	const size = 1 << 20

	m := NewMemory(size, _wholeShare)
	for i := range 1000 {
		m.Set("tnt_1", fmt.Appendf(nil, "k%d", i), entry(4<<10), time.Minute)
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
	s.init(3*(_entryOverhead+100), _wholeShare)

	set := func(k string) {
		e := entry(100 - 1 - len("Etag") - 2)
		s.set("tnt_1", &item{key: k, entry: e,
			expires: time.Now().Add(time.Minute),
			size:    int64(len(k)) + entrySize(e)})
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
	m := NewMemory(1<<20, _wholeShare)
	m.Set("tnt_1", []byte("k"), entry(10), time.Minute)
	m.Set("tnt_1", []byte("k"), entry(20), time.Minute)

	got, ok := m.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Len(t, got.Body, 20)

	s := m.shard([]byte("k"))
	assert.Equal(t, int64(1)+entrySize(entry(20)), s.size)
}

// fill gives m n entries of tenant, 4 KiB each, and returns how many of them
// it still holds.
func fill(m *Memory, tenant string, n int) int {
	for i := range n {
		m.Set(tenant, fmt.Appendf(nil, "%s/%d", tenant, i), entry(4<<10),
			time.Minute)
	}

	return held(m, tenant, n)
}

// held how many of the n entries fill gave m for tenant it holds.
func held(m *Memory, tenant string, n int) int {
	got := 0
	for i := range n {
		if _, ok := m.Get(context.Background(),
			fmt.Appendf(nil, "%s/%d", tenant, i)); ok {
			got++
		}
	}

	return got
}

// TestMemoryBoundsATenant a tenant that caches without end evicts its own
// entries only, and stays within its share.
func TestMemoryBoundsATenant(t *testing.T) {
	const size, few = 4 << 20, 100
	m := NewMemory(size, 25)
	kept := fill(m, "tnt_small", few)
	require.Equal(t, few, kept)

	fill(m, "tnt_big", 5000)

	assert.Equal(t, few, held(m, "tnt_small", few))
	for i := range m.shards {
		s := &m.shards[i]
		assert.LessOrEqual(t, s.tenants["tnt_big"].size, s.share)
		assert.Equal(t, int64(size/_shards/4), s.share)
	}
}

// TestMemoryFullOfTenants the tenants together hold no more than the size,
// though their shares add up to more.
func TestMemoryFullOfTenants(t *testing.T) {
	const size = 1 << 20
	m := NewMemory(size, 50)
	for i := range 4 {
		fill(m, fmt.Sprintf("tnt_%d", i), 500)
	}

	var total int64
	for i := range m.shards {
		s := &m.shards[i]
		total += s.size

		var byTenant int64
		for _, h := range s.tenants {
			byTenant += h.size
			assert.Positive(t, h.lru.Len())
		}

		assert.Equal(t, s.size, byTenant)
		assert.Equal(t, len(s.items), s.lru.Len())
	}

	assert.LessOrEqual(t, total, int64(size))
	assert.Positive(t, held(m, "tnt_3", 500))
}

func TestMemoryDropsATenant(t *testing.T) {
	const n = 50
	m := NewMemory(4<<20, 25)
	fill(m, "tnt_1", n)
	fill(m, "tnt_2", n)

	m.Drop("tnt_1")
	m.Drop("tnt_unknown")

	assert.Zero(t, held(m, "tnt_1", n))
	assert.Equal(t, n, held(m, "tnt_2", n))
	for i := range m.shards {
		assert.NotContains(t, m.shards[i].tenants, "tnt_1")
	}
}

func TestMemorySkipsAnEntryLargerThanAShare(t *testing.T) {
	m := NewMemory(_shards*(8<<10), 50)
	m.Set("tnt_1", []byte("big"), entry(5<<10), time.Minute)
	m.Set("tnt_1", []byte("small"), entry(1<<10), time.Minute)

	_, ok := m.Get(context.Background(), []byte("big"))
	assert.False(t, ok)
	_, ok = m.Get(context.Background(), []byte("small"))
	assert.True(t, ok)
}
