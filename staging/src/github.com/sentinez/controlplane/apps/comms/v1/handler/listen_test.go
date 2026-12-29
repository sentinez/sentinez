// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package commshdl

import (
	"context"
	"testing"
	"testing/synctest"

	commsrepos "github.com/sentinez/controlplane/apps/comms/v1/repos"
	notificationmock "github.com/sentinez/controlplane/apps/comms/v1/repos/notifications/mock"
	"github.com/sentinez/pkg/szerror"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// feed a subscription to the ids sent, lost once it is closed.
type feed chan string

func (f feed) Next(ctx context.Context) (string, error) {
	select {
	case id, ok := <-f:
		if !ok {
			return "", assert.AnError
		}
		return id, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (feed) Close(context.Context) error { return nil }

// feeds opens each feed in turn, a nil one failing.
func feeds(all ...feed) commsrepos.Listen {
	return func(context.Context) (commsrepos.Subscription, error) {
		next := all[0]
		all = all[1:]
		if next == nil {
			return nil, assert.AnError
		}
		return next, nil
	}
}

// running runs the handler of listen in the bubble of t, whose repo it
// returns with what its hub publishes.
func running(t *testing.T, listen commsrepos.Listen,
) (*Comms, *notificationmock.MockINotification, <-chan *commspb.Notification) {
	t.Helper()

	repo := notificationmock.NewMockINotification(t)
	h := NewListening(repo, nil, listen)
	got, unsubscribe := h.hub.Subscribe(tenantFilter())
	t.Cleanup(unsubscribe)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done)
	})

	return h, repo, got
}

// stored makes the repo list ns, the newest first, once.
func stored(repo *notificationmock.MockINotification,
	ns ...*commspb.Notification) {
	repo.EXPECT().List(mock.Anything, mock.Anything).
		Return(&commspb.ListNotificationsResponse{Notifications: ns}, nil).
		Once()
}

func TestRunPublishesThoseOfOtherProcesses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := make(feed)
		h, repo, got := running(t, feeds(f))
		old, own := notificationOf("tnt_a"), notificationOf("tnt_a")
		other := notificationOf("tnt_a")
		stored(repo, old)
		repo.EXPECT().Get(mock.Anything, "ntf_deleted").
			Return(nil, szerror.ErrNotFound)
		repo.EXPECT().Get(mock.Anything, other.GetId()).Return(other, nil)

		h.hub.Publish(own)
		f <- own.GetId() // not read again
		f <- "ntf_deleted"
		f <- other.GetId()
		synctest.Wait()

		assert.Len(t, got, 2)
		assert.Equal(t, own, <-got)
		assert.Equal(t, other, <-got)
	})
}

func TestRunCatchesUpWhenLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lost, f := make(feed), make(feed)
		_, repo, got := running(t, feeds(nil, lost, nil, f))
		old := notificationOf("tnt_a")
		first, second := notificationOf("tnt_a"), notificationOf("tnt_a")
		stored(repo, old)
		stored(repo, second, first, old)

		close(lost)
		f <- second.GetId() // published by then: not read
		synctest.Wait()

		assert.Len(t, got, 2)
		assert.Equal(t, first, <-got)
		assert.Equal(t, second, <-got)
	})
}
