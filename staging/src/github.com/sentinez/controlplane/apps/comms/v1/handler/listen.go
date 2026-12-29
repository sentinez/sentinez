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
	"fmt"
	"slices"
	"time"

	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szlog"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

const (
	// _missedPage how many of the latest notifications are read once the
	// subscription is open again: more missed ones are not streamed.
	_missedPage = 50

	_retryStart = time.Second
	_retryMax   = 30 * time.Second
)

// Run sends the notifications the other processes store to the open streams
// of this one, until ctx is done. It subscribes again when the subscription
// is lost, and then sends those it missed.
func (c *Comms) Run(ctx context.Context) error {
	if c.listen == nil {
		<-ctx.Done()
		return nil
	}

	var opened bool
	for wait := _retryStart; ctx.Err() == nil; wait = min(wait*2, _retryMax) {
		ok, err := c.relay(ctx, opened)
		if ctx.Err() != nil {
			return nil
		}

		if ok {
			opened, wait = true, _retryStart
		}

		szlog.Warnf("comms: listen: %v, again in %s", err, wait)
		sleep(ctx, wait)
	}

	return nil
}

// relay publishes the notifications of a new subscription until it is over;
// it tells whether it was open. Those stored before are published only when
// again, a subscription having been lost.
func (c *Comms) relay(ctx context.Context, again bool) (bool, error) {
	sub, err := c.listen(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = sub.Close(context.WithoutCancel(ctx)) }()

	// after listen: nothing stored in between is missed
	if err := c.catchUp(ctx, again); err != nil {
		return false, err
	}

	for {
		id, err := sub.Next(ctx)
		if err != nil {
			return true, err
		}

		c.publishStored(ctx, id)
	}
}

// catchUp publishes the latest notifications, the oldest first, or only
// remembers them when publish is false: the console lists them.
func (c *Comms) catchUp(ctx context.Context, publish bool) error {
	resp, err := c.notifications.List(ctx, &commspb.ListNotificationsRequest{
		Page: &typepb.Pages{Index: 1, Size: _missedPage},
	})
	if err != nil {
		return fmt.Errorf("latest notifications: %w", err)
	}

	for _, n := range slices.Backward(resp.GetNotifications()) {
		if publish {
			c.hub.Publish(n)
		} else {
			c.hub.Skip(n.GetId())
		}
	}

	return nil
}

// publishStored reads the notification of id and publishes it, unless this
// process did when it stored it.
func (c *Comms) publishStored(ctx context.Context, id string) {
	if c.hub.Published(id) {
		return
	}

	n, err := c.notifications.Get(ctx, id)
	switch {
	case err == nil:
		c.hub.Publish(n)
	case !szerror.IsNotFound(err):
		szlog.Warnf("comms: notification %s not streamed: %v", id, err)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
