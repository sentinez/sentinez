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

// Package szhttptest helps the tests of what connects to the upstreams.
package szhttptest

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
)

// Quota is a szhttp.ConnQuota of Most places.
type Quota struct {
	Most int64
	held atomic.Int64
}

var _ szhttp.ConnQuota = (*Quota)(nil)

// Acquire implements szhttp.ConnQuota.
func (q *Quota) Acquire() (func(), error) {
	if q.held.Add(1) > q.Most {
		q.held.Add(-1)
		return nil, szhttp.ErrConnQuota
	}

	return func() { q.held.Add(-1) }, nil
}

// Held the places taken now.
func (q *Quota) Held() int64 { return q.held.Load() }

// AssertFreed asserts that every place is given back, by now or soon.
func (q *Quota) AssertFreed(t testing.TB) {
	t.Helper()

	assert.Eventually(t, func() bool { return q.Held() == 0 },
		5*time.Second, 5*time.Millisecond)
}
