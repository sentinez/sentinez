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

package queue

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _t0 = time.Unix(1_700_000_000, 0)

func testLimits(n int) Limits {
	return Limits{Max: n, Idle: time.Minute, Claim: 30 * time.Second}
}

func TestQueueEnterAdmitsUpToMax(t *testing.T) {
	q := New(testLimits(2))

	assert.Equal(t, Ticket{Number: 1, Admitted: true}, q.Enter(_t0))
	assert.Equal(t, Ticket{Number: 2, Admitted: true}, q.Enter(_t0))
	assert.Equal(t, Ticket{Number: 3, Position: 1}, q.Enter(_t0))
	assert.Equal(t, Ticket{Number: 4, Position: 2}, q.Enter(_t0))
}

// visitTest a visit to a queue admitting one visitor, that gave three
// tickets at _t0.
type visitTest struct {
	name       string
	giveTicket uint64
	giveAfter  time.Duration
	want       Ticket
}

func visitTests() []visitTest {
	return []visitTest{
		{
			name:       "admitted ticket goes through",
			giveTicket: 1,
			giveAfter:  10 * time.Second,
			want:       Ticket{Number: 1, Admitted: true},
		},
		{
			name:       "waiting ticket keeps its position",
			giveTicket: 3,
			giveAfter:  10 * time.Second,
			want:       Ticket{Number: 3, Position: 2},
		},
		{
			name:       "unknown ticket enters again",
			giveTicket: 99,
			want:       Ticket{Number: 4, Position: 3},
		},
		{
			name:       "zero ticket enters again",
			giveTicket: 0,
			want:       Ticket{Number: 4, Position: 3},
		},
		{
			name:       "expired place enters again, at the end",
			giveTicket: 1,
			giveAfter:  2 * time.Minute,
			want:       Ticket{Number: 4, Position: 2},
		},
	}
}

func TestQueueVisit(t *testing.T) {
	for _, tt := range visitTests() {
		t.Run(tt.name, func(t *testing.T) {
			q := New(testLimits(1))
			for range 3 {
				q.Enter(_t0)
			}

			got := q.Visit(tt.giveTicket, _t0.Add(tt.giveAfter))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestQueueAdmitsInOrder(t *testing.T) {
	q := New(testLimits(1))
	q.Enter(_t0) // 1, admitted
	q.Enter(_t0) // 2 waits
	q.Enter(_t0) // 3 waits

	// 1 expires: 2 is next, not 3 nor a newcomer
	later := _t0.Add(2 * time.Minute)
	assert.Equal(t, Ticket{Number: 3, Position: 1}, q.Visit(3, later))
	assert.Equal(t, Ticket{Number: 4, Position: 2}, q.Enter(later))
	assert.Equal(t, Ticket{Number: 2, Admitted: true}, q.Visit(2, later))
}

func TestQueueUnclaimedTicketLosesItsPlace(t *testing.T) {
	q := New(testLimits(1))
	q.Enter(_t0) // 1, admitted
	q.Enter(_t0) // 2 waits
	q.Enter(_t0) // 3 waits

	// 1 expires, 2 is admitted but never comes back for its place
	at := _t0.Add(2 * time.Minute)
	assert.Equal(t, uint64(1), q.Visit(3, at).Position)

	at = at.Add(time.Minute)
	assert.Equal(t, Ticket{Number: 3, Admitted: true}, q.Visit(3, at))
}

func TestQueueVisitKeepsThePlace(t *testing.T) {
	q := New(testLimits(1))
	q.Enter(_t0)
	q.Enter(_t0)

	for i := 1; i <= 5; i++ {
		at := _t0.Add(time.Duration(i) * 50 * time.Second)
		require.True(t, q.Visit(1, at).Admitted, "visit %d", i)
		require.False(t, q.Visit(2, at).Admitted, "visit %d", i)
	}
}

func TestQueueSetLimits(t *testing.T) {
	q := New(testLimits(1))
	q.Enter(_t0)
	q.Enter(_t0) // 2 waits

	q.SetLimits(testLimits(2))
	assert.Equal(t, testLimits(2), q.limits)
	assert.Equal(t, Ticket{Number: 2, Admitted: true},
		q.Visit(2, _t0.Add(2*time.Second)))
}

func TestQueueLowerLimitAdmitsNoOne(t *testing.T) {
	q := New(testLimits(2))
	q.Enter(_t0)
	q.Enter(_t0)

	q.SetLimits(testLimits(1))
	assert.Equal(t, Ticket{Number: 3, Position: 1}, q.Enter(_t0))
	assert.True(t, q.Visit(2, _t0).Admitted)
}

// TestNewMakesNoRoomForMax the places are allocated as they are taken: Max
// comes from a setting, and more of them than the memory holds is no reason
// to fail.
func TestNewMakesNoRoomForMax(t *testing.T) {
	q := New(testLimits(1_000_000_000_000))

	assert.True(t, q.Enter(_t0).Admitted)
}
