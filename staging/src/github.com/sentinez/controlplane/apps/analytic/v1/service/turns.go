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

package analyticsvc

import (
	"context"
	"time"

	"golang.org/x/sync/semaphore"
)

// turns bounds the heavy queries of a kind computed at once by the process,
// as they share the connections of every other call, and how long each lasts.
type turns struct {
	sem     *semaphore.Weighted
	timeout time.Duration
}

// newTurns the turns of limit queries at once, of at most timeout each.
func newTurns(limit int64, timeout time.Duration) *turns {
	return &turns{sem: semaphore.NewWeighted(limit), timeout: timeout}
}

// inTurn runs query in a turn of t: the wait for it and query last at most
// its timeout together, a context.DeadlineExceeded after.
func inTurn[T any](ctx context.Context, t *turns,
	query func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	if err := t.sem.Acquire(ctx, 1); err != nil {
		var zero T
		return zero, err
	}
	defer t.sem.Release(1)

	return query(ctx)
}
