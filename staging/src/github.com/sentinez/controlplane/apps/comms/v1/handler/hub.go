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

package commshdl

import (
	"sync"

	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

// _subscriberBuffer is the number of notifications a subscriber may lag
// behind before the next ones are dropped for it.
const _subscriberBuffer = 16

// _published is the number of notifications the hub remembers, to publish
// each once. It must exceed _missedPage by far.
const _published = 1024

// Hub fans the published notifications out to the open streams, each
// those its filter matches. A slow stream loses notifications rather than
// block the publisher.
//
// A notification reaches it twice, from the call that stores it and from the
// database (see Comms.Run): it is published the first time only.
type Hub struct {
	mu   sync.Mutex
	subs map[chan *commspb.Notification]filter

	// published the ids of the last notifications; order holds them too, the
	// oldest at next once it is full.
	published map[string]struct{}
	order     []string
	next      int
}

// filter tells whether a subscriber receives a notification.
type filter func(*commspb.Notification) bool

// NewHub returns a hub without subscribers.
func NewHub() *Hub {
	return &Hub{
		subs:      make(map[chan *commspb.Notification]filter),
		published: make(map[string]struct{}),
	}
}

// Published tells whether the notification of id was published already.
func (h *Hub) Published(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	_, ok := h.published[id]

	return ok
}

// Skip remembers the notification of id as published, without sending it.
func (h *Hub) Skip(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.remember(id)
}

// remember id, forgetting the oldest one past _published; false when it is
// remembered already. The caller holds mu.
func (h *Hub) remember(id string) bool {
	if _, ok := h.published[id]; ok {
		return false
	}

	h.published[id] = struct{}{}
	if len(h.order) < _published {
		h.order = append(h.order, id)
		return true
	}

	delete(h.published, h.order[h.next])
	h.order[h.next] = id
	h.next = (h.next + 1) % _published

	return true
}

// Publish sends n to every subscriber whose filter matches it, unless it was
// published already. It never blocks.
func (h *Hub) Publish(n *commspb.Notification) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.remember(n.GetId()) {
		return
	}

	for ch, match := range h.subs {
		if !match(n) {
			continue
		}

		select {
		case ch <- n:
		default:
		}
	}
}

// Subscribe returns the channel of the notifications published from now
// on that match, and the function that ends the subscription.
func (h *Hub) Subscribe(
	match filter) (<-chan *commspb.Notification, func()) {
	ch := make(chan *commspb.Notification, _subscriberBuffer)

	h.mu.Lock()
	h.subs[ch] = match
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

// tenantFilter matches the notifications of tenantIds; of every tenant
// when there are none.
func tenantFilter(tenantIds ...string) filter {
	if len(tenantIds) == 0 {
		return func(*commspb.Notification) bool { return true }
	}

	set := make(map[string]struct{}, len(tenantIds))
	for _, id := range tenantIds {
		set[id] = struct{}{}
	}

	return func(n *commspb.Notification) bool {
		_, ok := set[n.GetTenantId()]
		return ok
	}
}
