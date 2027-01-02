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

package api

import (
	"context"
	"errors"
	"time"
)

// Clock the context of a call, done once the call took its time limit, the
// parts excluded aside (Exclude), which a deadline cannot do.
type Clock struct {
	context.Context

	cancel context.CancelCauseFunc
	timer  *time.Timer
	end    time.Time
}

// NewClock the Clock of a call starting now, for limit at most, done with
// ctx too. Stop releases it.
func NewClock(ctx context.Context, limit time.Duration) *Clock {
	c := &Clock{end: time.Now().Add(limit)}
	c.Context, c.cancel = context.WithCancelCause(ctx)
	c.timer = time.AfterFunc(limit, func() {
		c.cancel(context.DeadlineExceeded)
	})

	return c
}

// Err implements context.Context: context.DeadlineExceeded past the limit.
func (c *Clock) Err() error {
	err := c.Context.Err()
	if err != nil && errors.Is(context.Cause(c.Context),
		context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}

	return err
}

// Stop ends the call.
func (c *Clock) Stop() {
	c.timer.Stop()
	c.cancel(context.Canceled)
}

// Exclude runs f, whose time does not count. Only the goroutine of the call
// may call it.
func (c *Clock) Exclude(f func()) {
	left := time.Until(c.end)
	if c.timer.Stop() {
		defer func() {
			c.end = time.Now().Add(left)
			c.timer.Reset(left)
		}()
	}

	f()
}
