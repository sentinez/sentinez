// Copyright 2025 Duc-Hung Ho.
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

// Package queue is the queue of a waiting room: it admits a bounded
// number of visitors at once and lines up the others, admitted in the
// order they came.
package queue

import (
	"sync"
	"time"
)

// _sweepEvery how often the expired places are freed, at most.
const _sweepEvery = time.Second

// Limits of a Queue.
type Limits struct {
	// Max the visitors admitted at once; at least 1
	Max int
	// Idle how long an admitted visitor keeps its place without a visit
	Idle time.Duration
	// Claim how long a ticket admitted while it waited keeps its place
	// before its visitor comes back for it
	Claim time.Duration
}

// Ticket the place of a visitor in a Queue.
type Ticket struct {
	// Number the ticket of the visitor, from 1
	Number uint64
	// Admitted the visitor goes through
	Admitted bool
	// Position how many tickets are admitted before this one, itself
	// included: 1 is next; 0 when Admitted
	Position uint64
}

// Queue gives each visitor a ticket, in order, and admits the tickets in
// that order as long as fewer than Limits.Max are admitted. It holds the
// admitted tickets only: the waiting ones are two counters. It runs no
// goroutine; the expired places are freed as visitors come.
type Queue struct {
	mu sync.Mutex
	// active the admitted tickets, and when each loses its place
	active map[uint64]time.Time
	// issued the last ticket given, admitted the last one admitted: the
	// tickets after admitted wait
	issued, admitted uint64
	lastSweep        time.Time
	limits           Limits
}

// New returns an empty Queue with limits l. It makes no room for l.Max places,
// which a setting chooses: they are allocated as visitors take them.
func New(l Limits) *Queue {
	return &Queue{active: make(map[uint64]time.Time), limits: l}
}

// SetLimits replaces the limits of q, keeping its tickets: a lower Max
// admits no one until the admitted ones are fewer than it.
func (q *Queue) SetLimits(l Limits) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.limits = l
}

// Enter gives a ticket to a visitor that has none: admitted at once when
// nobody waits and a place is free.
func (q *Queue) Enter(now time.Time) Ticket {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.enter(now)
}

// Visit returns the place of the visitor holding ticket, admitting the
// waiting tickets whose turn came. A visit keeps an admitted ticket in
// place for Limits.Idle more. A ticket q did not give, or one whose place
// expired, is given up: the visitor enters again, at the end of the line.
func (q *Queue) Visit(ticket uint64, now time.Time) Ticket {
	q.mu.Lock()
	defer q.mu.Unlock()

	if ticket == 0 || ticket > q.issued {
		return q.enter(now)
	}

	if ticket > q.admitted {
		q.advance(now)
	}

	if ticket > q.admitted {
		return Ticket{Number: ticket, Position: ticket - q.admitted}
	}

	if until, ok := q.active[ticket]; !ok || now.After(until) {
		delete(q.active, ticket)
		return q.enter(now)
	}

	q.active[ticket] = now.Add(q.limits.Idle)

	return Ticket{Number: ticket, Admitted: true}
}

// enter is Enter, q locked.
func (q *Queue) enter(now time.Time) Ticket {
	q.advance(now)

	q.issued++
	if q.admitted == q.issued-1 && len(q.active) < q.limits.Max {
		q.admitted = q.issued
		q.active[q.issued] = now.Add(q.limits.Idle)

		return Ticket{Number: q.issued, Admitted: true}
	}

	return Ticket{Number: q.issued, Position: q.issued - q.admitted}
}

// advance frees the expired places, then admits the waiting tickets in
// order while a place is free: each keeps it for Limits.Claim, until its
// visitor comes back.
func (q *Queue) advance(now time.Time) {
	q.sweep(now)

	for q.admitted < q.issued && len(q.active) < q.limits.Max {
		q.admitted++
		q.active[q.admitted] = now.Add(q.limits.Claim)
	}
}

// sweep frees the expired places, at most once every _sweepEvery.
func (q *Queue) sweep(now time.Time) {
	if now.Sub(q.lastSweep) < _sweepEvery {
		return
	}

	q.lastSweep = now
	for ticket, until := range q.active {
		if now.After(until) {
			delete(q.active, ticket)
		}
	}
}
