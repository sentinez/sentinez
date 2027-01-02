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
	"container/list"
	"context"
	"hash/maphash"
	"strings"
	"sync"
	"time"
)

// _shards splits a Memory so that its lookups contend less: each shard
// has its own lock and an equal share of the size.
const _shards = 16

// _entryOverhead is what an entry costs besides its key, headers and
// body: the list element, the map slot and the Entry.
const _entryOverhead = 256

var _ Store = (*Memory)(nil)

// Memory is a Store in the memory of this edge, holding at most size
// bytes: the least recently used entries are evicted past it. An entry
// larger than a shard (size / 16) is not kept.
type Memory struct {
	seed   maphash.Seed
	shards [_shards]shard
}

// NewMemory a Memory of size bytes.
func NewMemory(size int) *Memory {
	m := &Memory{seed: maphash.MakeSeed()}
	for i := range m.shards {
		m.shards[i].init(int64(size / _shards))
	}

	return m
}

// Get implements Store.
func (m *Memory) Get(_ context.Context, key []byte) (*Entry, bool) {
	return m.shard(key).get(key, time.Now())
}

// Set implements Store: e is copied, unless it does not fit.
func (m *Memory) Set(key []byte, e *Entry, ttl time.Duration) {
	s := m.shard(key)

	size := int64(len(key)) + entrySize(e)
	if size > s.max {
		return
	}

	s.set(&item{key: string(key), entry: clone(e),
		expires: time.Now().Add(ttl), size: size})
}

// Close implements Store.
func (*Memory) Close(context.Context) error { return nil }

// shard the shard of key.
func (m *Memory) shard(key []byte) *shard {
	return &m.shards[maphash.Bytes(m.seed, key)%_shards]
}

// shard is an LRU of at most max bytes.
type shard struct {
	mu    sync.Mutex
	items map[string]*list.Element
	// lru the items, the most recently used first
	lru  list.List
	size int64
	max  int64
}

// item is the value of the elements of shard.lru.
type item struct {
	key     string
	entry   *Entry
	expires time.Time
	size    int64
}

func (s *shard) init(maxSize int64) {
	s.items = make(map[string]*list.Element)
	s.max = maxSize
}

// get the entry of key, unless it expired at now.
func (s *shard) get(key []byte, now time.Time) (*Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	el, ok := s.items[string(key)]
	if !ok {
		return nil, false
	}

	it, _ := el.Value.(*item)
	if !now.Before(it.expires) {
		s.remove(el)
		return nil, false
	}

	s.lru.MoveToFront(el)

	return it.entry, true
}

// set keeps it, no larger than s, evicting the least recently used
// entries to make room.
func (s *shard) set(it *item) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if el, ok := s.items[it.key]; ok {
		s.remove(el)
	}

	for s.size+it.size > s.max {
		s.remove(s.lru.Back())
	}

	s.items[it.key] = s.lru.PushFront(it)
	s.size += it.size
}

// remove drops el.
func (s *shard) remove(el *list.Element) {
	it, _ := s.lru.Remove(el).(*item)
	delete(s.items, it.key)
	s.size -= it.size
}

// entrySize the bytes e holds, roughly.
func entrySize(e *Entry) int64 {
	size, _ := headerSize(e.Headers)

	return int64(_entryOverhead + size + len(e.Body))
}

// clone a deep copy of e.
func clone(e *Entry) *Entry {
	c := &Entry{
		StatusCode: e.StatusCode,
		Headers:    make(map[string][][]byte, len(e.Headers)),
		Body:       append([]byte(nil), e.Body...),
	}

	for k, vs := range e.Headers {
		cvs := make([][]byte, len(vs))
		for i, v := range vs {
			cvs[i] = append([]byte(nil), v...)
		}

		// on Hertz the names point into the response, used again
		c.Headers[strings.Clone(k)] = cvs
	}

	return c
}
