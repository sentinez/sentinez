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

	"github.com/sentinez/sentinez/internal/sentineztransp"
)

// _idleAfter how long a connection carries nothing before it is taken for
// closed: longer than an open one can, the keepalive of TCP (15s) and the
// idle timeout of the edge (2m) being shorter.
const _idleAfter = 3 * time.Minute

// flowTable counts the packets of the connections: a
// sentineztransp.Context.
type flowTable interface {
	Track(flow sentineztransp.Flow) (sentineztransp.Stats, error)
	Lookup(flow sentineztransp.Flow) (sentineztransp.Stats, error)
	Untrack(flow sentineztransp.Flow) error
	Flows(visit func(sentineztransp.Flow, sentineztransp.Stats)) error
}

var _ flowTable = (*sentineztransp.Context)(nil)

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
	// flows how many addresses its client had, that are still counted: more
	// than one after a QUIC connection moved to another network
	flows int
	// usage what it carried since the last collect
	usage sentineztransp.Stats
}

// tracked is an address of the client of a connection.
type tracked struct {
	conn *conn
	// last what was summed of it already, seen when it last grew
	last sentineztransp.Stats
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
	flows map[sentineztransp.Flow]*tracked
	// claimed the bytes counted before their connection was tracked
	claimed uint64
}

func newMeter(table flowTable, now func() time.Time) *meter {
	return &meter{
		table: table,
		now:   now,
		conns: make(map[uint64]*conn),
		flows: make(map[sentineztransp.Flow]*tracked),
	}
}

// track counts the traffic of flow in the connection id, of o, from now on,
// with what it carried before it was tracked. A connection told with another
// flow has moved: both count in it. The flow of a closed connection may come
// back with another one: what it carried stays with the first.
func (m *meter) track(id uint64, flow sentineztransp.Flow, o owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.conns[id]
	if !ok {
		c = &conn{usageKey: usageKey{owner: o, proto: flow.Proto}}
	}

	if err := m.follow(c, flow); err != nil {
		return err
	}

	m.conns[id] = c

	return nil
}

// follow counts flow in c.
func (m *meter) follow(c *conn, flow sentineztransp.Flow) error {
	if t, ok := m.flows[flow]; ok {
		return m.handOver(flow, t, c)
	}

	before, err := m.table.Track(flow)
	if err != nil {
		return err
	}

	m.claimed += before.BytesIn + before.BytesOut
	m.flows[flow] = &tracked{conn: c, seen: m.now()}
	c.flows++
	c.add(before)

	return nil
}

// handOver gives flow, tracked as t, to c.
func (m *meter) handOver(flow sentineztransp.Flow, t *tracked,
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
// connections idle for _idleAfter. The traffic of a failed one is in the
// next.
func (m *meter) collect() (map[usageKey]sentineztransp.Stats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	err := m.table.Flows(func(flow sentineztransp.Flow,
		stats sentineztransp.Stats) {
		if t, ok := m.flows[flow]; ok {
			m.grow(t, stats)
		}
	})
	if err != nil {
		return nil, err
	}

	err = m.forgetIdle()

	return m.sum(), err
}

// sum takes the usage of the connections, and forgets those without a flow.
func (m *meter) sum() map[usageKey]sentineztransp.Stats {
	sums := make(map[usageKey]sentineztransp.Stats)
	for id, c := range m.conns {
		if c.usage != (sentineztransp.Stats{}) {
			sums[c.usageKey] = plus(sums[c.usageKey], c.usage)
			c.usage = sentineztransp.Stats{}
		}

		if c.flows == 0 {
			delete(m.conns, id)
		}
	}

	return sums
}

// forgetIdle stops counting the flows idle for _idleAfter.
func (m *meter) forgetIdle() error {
	now := m.now()
	for flow, t := range m.flows {
		if now.Sub(t.seen) < _idleAfter {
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
func (m *meter) grow(t *tracked, stats sentineztransp.Stats) {
	if stats == t.last {
		return
	}

	t.conn.add(since(stats, t.last))
	t.last = stats
	t.seen = m.now()
}

func (c *conn) add(stats sentineztransp.Stats) {
	c.usage = plus(c.usage, stats)
}

func plus(a, b sentineztransp.Stats) sentineztransp.Stats {
	return sentineztransp.Stats{
		BytesIn:    a.BytesIn + b.BytesIn,
		BytesOut:   a.BytesOut + b.BytesOut,
		PacketsIn:  a.PacketsIn + b.PacketsIn,
		PacketsOut: a.PacketsOut + b.PacketsOut,
	}
}

// since what was counted between last and stats, which only grow.
func since(stats, last sentineztransp.Stats) sentineztransp.Stats {
	return sentineztransp.Stats{
		BytesIn:    stats.BytesIn - last.BytesIn,
		BytesOut:   stats.BytesOut - last.BytesOut,
		PacketsIn:  stats.PacketsIn - last.PacketsIn,
		PacketsOut: stats.PacketsOut - last.PacketsOut,
	}
}
