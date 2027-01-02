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

package szlog

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestThrottleIsDueOncePerInterval(t *testing.T) {
	const every = 10 * time.Second
	var throttle Throttle
	now := time.Unix(1000, 0)

	_, due := throttle.Due(now, every)
	assert.True(t, due, "the first time")

	_, due = throttle.Due(now.Add(every-1), every)
	assert.False(t, due)

	since, due := throttle.Due(now.Add(every+time.Second), every)
	assert.True(t, due)
	assert.Equal(t, every+time.Second, since)
}

func TestThrottleRestart(t *testing.T) {
	const every = 10 * time.Second
	var throttle Throttle
	now := time.Unix(1000, 0)
	throttle.Restart(now)

	_, due := throttle.Due(now.Add(every-1), every)
	assert.False(t, due, "not due at once")

	assert.Equal(t, 2*time.Second, throttle.Restart(now.Add(2*time.Second)))
}

func TestThrottleTellsOne(t *testing.T) {
	var (
		throttle Throttle
		wg       sync.WaitGroup
		told     atomic.Int32
	)
	now := time.Now()

	for range 16 {
		wg.Go(func() {
			if _, due := throttle.Due(now, time.Minute); due {
				told.Add(1)
			}
		})
	}
	wg.Wait()

	assert.Equal(t, int32(1), told.Load())
}
