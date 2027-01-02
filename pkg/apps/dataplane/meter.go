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

package dataplane

import (
	"sync"
	"time"

	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
)

// _idleAfter how long a connection carries nothing before it is taken for
// closed: longer than an open one can, the keepalive of TCP (15s) and the
// idle timeout of the edge (2m) being shorter.
const _idleAfter = 3 * time.Minute

// _endAfter how long a connection the edge closed carries nothing before its
// address is forgotten: the kernel may still be sending its last bytes, which
// it gets _idleAfter for at most.
const _endAfter = 5 * time.Second

// _maxWaiting the most addresses waiting for room in the flowTable, as many
// as it has: max_entries of flows, in sz_monitor.h.
const _maxWaiting = 262144

// flowTable counts the packets of the connections: a
// dmztransport.Context.
type flowTable interface {
	Track(flow dmztransport.Flow) (dmztransport.Stats, error)
	Lookup(flow dmztransport.Flow) (dmztransport.Stats, error)
	Untrack(flow dmztransport.Flow) error
	Flows(visit func(dmztransport.Flow, dmztransport.Stats)) error
}

var _ flowTable = (*dmztransport.Context)(nil)

// owner is whose traffic a connection carries.
type owner struct {
	resourceId string
	tenantId   string
}

// usageKey is what the traffic is summed by.
type usageKey struct {
	owner
	proto uint8
}

// conn is a connection of a meter, known by the id the edge gave it.
type conn struct {
	usageKey
	// flows how many addresses its client had, that are still counted or
	// waiting: more than one after a QUIC connection moved to another
	// network
	flows int
	// ended when the edge closed it, zero while it is open
	ended time.Time
	// usage what it carried since the last collect
	usage dmztransport.Stats
}

// tracked is an address of the client of a connection.
type tracked struct {
	conn *conn
	// last what was summed of it already, seen when it last grew
	last dmztransport.Stats
	seen time.Time
}

// meter counts the traffic of each connection, and sums it per resource and
// protocol. The kernel counts by address, the only thing it knows of a
// packet: the meter adds up those of a connection.
type meter struct {
	table flowTable
	now   func() time.Time

	mu    sync.Mutex
	conns map[uint64]*conn
	flows map[dmztransport.Flow]*tracked
	// waiting the flows the table refused, being full: tried again at each
	// collect
	waiting map[dmztransport.Flow]*conn
	// claimed the bytes counted before their connection was tracked
	claimed uint64
}

func newMeter(table flowTable, now func() time.Time) *meter {
	return &meter{
		table:   table,
		now:     now,
		conns:   make(map[uint64]*conn),
		flows:   make(map[dmztransport.Flow]*tracked),
		waiting: make(map[dmztransport.Flow]*conn),
	}
}

// track counts the traffic of flow in the connection id, of o, from now on,
// with what it carried before it was tracked. A connection told with another
// flow has moved: both count in it. The flow of a closed connection may come
// back with another one: what it carried stays with the first. On an error
// flow waits, if there is room to, and is counted later.
func (m *meter) track(id uint64, flow dmztransport.Flow, o owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.conns[id]
	if !ok {
		c = &conn{usageKey: usageKey{owner: o, proto: flow.Proto}}
	}

	err := m.follow(c, flow)
	if c.flows != 0 {
		m.conns[id] = c
	}

	return err
}

// end the connection id, which the edge closed: collect forgets it soon. One
// that is not known is skipped.
func (m *meter) end(id uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if c, ok := m.conns[id]; ok && c.ended.IsZero() {
		c.ended = m.now()
	}
}

// follow counts flow in c.
func (m *meter) follow(c *conn, flow dmztransport.Flow) error {
	if t, ok := m.flows[flow]; ok {
		return m.handOver(flow, t, c)
	}

	before, err := m.table.Track(flow)
	if err != nil {
		m.wait(c, flow)
		return err
	}

	m.unwait(flow)
	m.claimed += before.BytesIn + before.BytesOut
	m.flows[flow] = &tracked{conn: c, seen: m.now()}
	c.flows++
	c.add(before)

	return nil
}

// wait has flow, of c, tried again at the next collect. It is left out when
// too many wait.
func (m *meter) wait(c *conn, flow dmztransport.Flow) {
	m.unwait(flow)

	if len(m.waiting) < _maxWaiting {
		m.waiting[flow] = c
		c.flows++
	}
}

// unwait forgets that flow waits, if it does.
func (m *meter) unwait(flow dmztransport.Flow) {
	if c, ok := m.waiting[flow]; ok {
		delete(m.waiting, flow)
		c.flows--
	}
}

// admit tracks the flows that wait, until the table is full again. Those of
// closed connections are left out.
func (m *meter) admit() {
	for flow, c := range m.waiting {
		if !c.ended.IsZero() {
			m.unwait(flow)
		}
	}

	for flow, c := range m.waiting {
		if err := m.follow(c, flow); err != nil {
			return
		}
	}
}

// handOver gives flow, tracked as t, to c.
func (m *meter) handOver(flow dmztransport.Flow, t *tracked,
	c *conn) error {
	if t.conn == c {
		return nil
	}

	stats, err := m.table.Lookup(flow)
	if err != nil {
		return err
	}

	m.grow(t, stats)
	t.conn.flows--
	c.flows++
	t.conn, t.seen = c, m.now()

	return nil
}

// collect returns the traffic since the last collect, and forgets the
// connections that are over: closed, or idle for _idleAfter. Those that wait
// take their room. The traffic of a failed one is in the next.
func (m *meter) collect() (map[usageKey]dmztransport.Stats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := m.table.Flows(func(flow dmztransport.Flow,
		stats dmztransport.Stats) {
		if t, ok := m.flows[flow]; ok {
			m.grow(t, stats)
		}
	})
	if err != nil {
		return nil, err
	}

	err = m.forget()
	m.admit()

	return m.sum(), err
}

// sum takes the usage of the connections, and forgets those without a flow.
func (m *meter) sum() map[usageKey]dmztransport.Stats {
	sums := make(map[usageKey]dmztransport.Stats)
	for id, c := range m.conns {
		if c.usage != (dmztransport.Stats{}) {
			sums[c.usageKey] = plus(sums[c.usageKey], c.usage)
			c.usage = dmztransport.Stats{}
		}

		if c.flows == 0 {
			delete(m.conns, id)
		}
	}

	return sums
}

// over whether t is of a connection that is closed at now.
func (t *tracked) over(now time.Time) bool {
	ended := t.conn.ended
	if ended.IsZero() {
		return now.Sub(t.seen) >= _idleAfter
	}

	return now.Sub(ended) >= _idleAfter ||
		now.Sub(ended) >= _endAfter && now.Sub(t.seen) >= _endAfter
}

// forget stops counting the flows that are over.
func (m *meter) forget() error {
	now := m.now()
	for flow, t := range m.flows {
		if !t.over(now) {
			continue
		}

		if err := m.table.Untrack(flow); err != nil {
			return err
		}

		delete(m.flows, flow)
		t.conn.flows--
	}

	return nil
}

// claimedBytes the bytes counted before their connection was tracked, since
// the start.
func (m *meter) claimedBytes() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.claimed
}

// grow adds what t carried since t.last to its connection.
func (m *meter) grow(t *tracked, stats dmztransport.Stats) {
	if stats == t.last {
		return
	}

	t.conn.add(since(stats, t.last))
	t.last = stats
	t.seen = m.now()
}

func (c *conn) add(stats dmztransport.Stats) {
	c.usage = plus(c.usage, stats)
}

func plus(a, b dmztransport.Stats) dmztransport.Stats {
	return dmztransport.Stats{
		BytesIn:    a.BytesIn + b.BytesIn,
		BytesOut:   a.BytesOut + b.BytesOut,
		PacketsIn:  a.PacketsIn + b.PacketsIn,
		PacketsOut: a.PacketsOut + b.PacketsOut,
	}
}

// since what was counted between last and stats, which only grow.
func since(stats, last dmztransport.Stats) dmztransport.Stats {
	return dmztransport.Stats{
		BytesIn:    stats.BytesIn - last.BytesIn,
		BytesOut:   stats.BytesOut - last.BytesOut,
		PacketsIn:  stats.PacketsIn - last.PacketsIn,
		PacketsOut: stats.PacketsOut - last.PacketsOut,
	}
}
