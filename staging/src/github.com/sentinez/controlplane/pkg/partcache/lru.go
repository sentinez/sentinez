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

package partcache

import (
	"container/list"
	"fmt"
	"sync"
	"time"
)

const (
	// _entryOverhead the bytes of an entry besides its value: the list
	// element, the map slot and the entry.
	_entryOverhead = 256
	// _maxShare the part of an lru one entry may take: a larger one would
	// drop too many others.
	_maxShare = 16
)

// entryKey names an entry: the start of its partition, in milliseconds, 0
// for a result read whole.
type entryKey struct {
	key   Key
	start int64
}

// flight the name of the load of the n partitions from k on.
func (k entryKey) flight(n int) string {
	return fmt.Sprintf("%x/%d/%d", k.key, k.start, n)
}

// entry is the value of the elements of lru.recent.
type entry struct {
	key     entryKey
	value   any
	size    int64
	expires time.Time
}

// lru holds entries of at most max bytes, the least recently used dropped
// past it.
type lru struct {
	mu    sync.Mutex
	items map[entryKey]*list.Element
	// recent the entries, the most recently used first.
	recent list.List
	size   int64
	max    int64
}

func newLRU(size int64) *lru {
	return &lru{items: make(map[entryKey]*list.Element), max: size}
}

// get the value of key, unless it expired at now.
func (l *lru) get(key entryKey, now time.Time) (any, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	el, ok := l.items[key]
	if !ok {
		return nil, false
	}

	e, ok := el.Value.(*entry)
	if !ok || !now.Before(e.expires) {
		l.remove(el)

		return nil, false
	}
	l.recent.MoveToFront(el)

	return e.value, true
}

// set keeps e, unless it is too large, in place of the one of its key.
func (l *lru) set(e *entry, now time.Time) {
	e.size += _entryOverhead

	l.mu.Lock()
	defer l.mu.Unlock()

	if el, ok := l.items[e.key]; ok {
		l.remove(el)
	}
	if e.size > l.max/_maxShare || !now.Before(e.expires) {
		return
	}

	for l.size+e.size > l.max {
		l.remove(l.recent.Back())
	}
	l.items[e.key] = l.recent.PushFront(e)
	l.size += e.size
}

// remove drops el.
func (l *lru) remove(el *list.Element) {
	e, ok := l.recent.Remove(el).(*entry)
	if !ok {
		return
	}
	delete(l.items, e.key)
	l.size -= e.size
}
