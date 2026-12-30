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
	"strconv"
	"testing"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	"github.com/stretchr/testify/assert"
)

// notificationOf a new notification of tenantId, its id unique as those
// stored: the hub publishes an id once.
func notificationOf(tenantId string) *commspb.Notification {
	return &commspb.Notification{Id: szrand.NewUUID(prefix.Notification),
		TenantId: tenantId}
}

func TestHubPublishesToMatchingSubscribers(t *testing.T) {
	hub := NewHub()
	a, unsubscribeA := hub.Subscribe(tenantFilter("tnt_a"))
	defer unsubscribeA()
	b, unsubscribeB := hub.Subscribe(tenantFilter("tnt_b"))
	defer unsubscribeB()

	n := notificationOf("tnt_a")
	hub.Publish(n)

	assert.Equal(t, n, <-a)
	assert.Empty(t, b)
}

func TestHubDropsForFullSubscriber(t *testing.T) {
	hub := NewHub()
	ch, unsubscribe := hub.Subscribe(tenantFilter())
	defer unsubscribe()

	// never blocks, even past the buffer
	for range _subscriberBuffer + 1 {
		hub.Publish(notificationOf("tnt_a"))
	}

	assert.Len(t, ch, _subscriberBuffer)
}

func TestHubUnsubscribe(t *testing.T) {
	hub := NewHub()
	ch, unsubscribe := hub.Subscribe(tenantFilter())
	unsubscribe()

	hub.Publish(notificationOf("tnt_a"))

	assert.Empty(t, ch)
}

func TestHubPublishesOnce(t *testing.T) {
	hub := NewHub()
	ch, unsubscribe := hub.Subscribe(tenantFilter())
	defer unsubscribe()

	n := notificationOf("tnt_a")
	hub.Publish(n)
	hub.Publish(n)

	assert.True(t, hub.Published(n.GetId()))
	assert.Len(t, ch, 1)
}

func TestHubForgetsTheOldest(t *testing.T) {
	hub := NewHub()
	for i := range _published + 2 {
		hub.Skip(strconv.Itoa(i))
	}

	assert.False(t, hub.Published("0"))
	assert.False(t, hub.Published("1"))
	assert.True(t, hub.Published("2"))
	assert.True(t, hub.Published(strconv.Itoa(_published+1)))
	assert.Len(t, hub.published, _published)
}
