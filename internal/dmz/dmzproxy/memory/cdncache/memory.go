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
// has its own lock and an equal part of the size.
const _shards = 16

// _entryOverhead is what an entry costs besides its key, headers and
// body: the list elements, the map slot, the item and the Entry.
const _entryOverhead = 320

// _wholeShare the share, in percent, of a tenant that may fill a Memory.
const _wholeShare = 100

var _ Store = (*Memory)(nil)

// Memory is a Store in the memory of this edge, holding at most size
// bytes, and at most a share of them per tenant. A tenant past its share
// evicts its own least recently used entries; once the tenants fill the
// Memory together, the least recently used entry of them all is evicted. An
// entry larger than the share of a tenant in a shard (size / 16 * share) is
// not kept.
type Memory struct {
	seed   maphash.Seed
	shards [_shards]shard
}

// NewMemory a Memory of size bytes, each tenant holding at most share percent
// of them.
func NewMemory(size, share int) *Memory {
	m := &Memory{seed: maphash.MakeSeed()}
	for i := range m.shards {
		m.shards[i].init(int64(size/_shards), share)
	}

	return m
}

// Get implements Store.
func (m *Memory) Get(_ context.Context, key []byte) (*Entry, bool) {
	return m.shard(key).get(key, time.Now())
}

// Set implements Store: e is copied, unless it does not fit.
func (m *Memory) Set(tenant string, key []byte, e *Entry,
	ttl time.Duration) {
	s := m.shard(key)

	size := int64(len(key)) + entrySize(e)
	if size > s.share {
		return
	}

	s.set(tenant, &item{key: string(key), entry: clone(e),
		expires: time.Now().Add(ttl), size: size})
}

// Drop implements Store.
func (m *Memory) Drop(tenant string) {
	for i := range m.shards {
		m.shards[i].drop(tenant)
	}
}

// Close implements Store.
func (*Memory) Close(context.Context) error { return nil }

// shard the shard of key.
func (m *Memory) shard(key []byte) *shard {
	return &m.shards[maphash.Bytes(m.seed, key)%_shards]
}

// shard holds at most max bytes, and share of each tenant.
type shard struct {
	mu    sync.Mutex
	items map[string]*item
	// tenants what each tenant with an entry holds
	tenants map[string]*holding
	// lru the items of all the tenants, the most recently used first
	lru   list.List
	size  int64
	max   int64
	share int64
}

// holding what a tenant holds of a shard.
type holding struct {
	tenant string
	// lru its items, the most recently used first
	lru  list.List
	size int64
}

// item an entry, in the lists of its shard and of its tenant.
type item struct {
	key     string
	entry   *Entry
	expires time.Time
	size    int64

	held    *holding
	inShard *list.Element
	inHeld  *list.Element
}

func (s *shard) init(maxSize int64, share int) {
	s.items = make(map[string]*item)
	s.tenants = make(map[string]*holding)
	s.max = maxSize
	s.share = maxSize * int64(share) / _wholeShare
}

// get the entry of key, unless it expired at now.
func (s *shard) get(key []byte, now time.Time) (*Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it, ok := s.items[string(key)]
	if !ok {
		return nil, false
	}

	if !now.Before(it.expires) {
		s.remove(it)
		return nil, false
	}

	s.lru.MoveToFront(it.inShard)
	it.held.lru.MoveToFront(it.inHeld)

	return it.entry, true
}

// set keeps it, no larger than the share of tenant, evicting the least
// recently used entries of tenant past its share, then those of all the
// tenants past the size of s.
func (s *shard) set(tenant string, it *item) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if old, ok := s.items[it.key]; ok {
		s.remove(old)
	}

	for h := s.tenants[tenant]; h != nil && h.size+it.size > s.share; {
		s.evict(&h.lru)
	}

	for s.size+it.size > s.max {
		s.evict(&s.lru)
	}

	s.add(tenant, it)
}

// add puts it first in the lists of s and of tenant.
func (s *shard) add(tenant string, it *item) {
	h := s.tenants[tenant]
	if h == nil {
		h = &holding{tenant: tenant}
		s.tenants[tenant] = h
	}

	it.held = h
	it.inShard, it.inHeld = s.lru.PushFront(it), h.lru.PushFront(it)
	s.items[it.key] = it
	s.size += it.size
	h.size += it.size
}

// drop removes the entries of tenant.
func (s *shard) drop(tenant string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	h := s.tenants[tenant]
	for h != nil && h.lru.Len() > 0 {
		s.evict(&h.lru)
	}
}

// evict removes the least recently used item of lru, which has one.
func (s *shard) evict(lru *list.List) {
	it, _ := lru.Back().Value.(*item)
	s.remove(it)
}

// remove drops it, and its tenant with its last entry.
func (s *shard) remove(it *item) {
	h := it.held
	s.lru.Remove(it.inShard)
	h.lru.Remove(it.inHeld)
	delete(s.items, it.key)
	s.size -= it.size
	h.size -= it.size

	if h.lru.Len() == 0 {
		delete(s.tenants, h.tenant)
	}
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
