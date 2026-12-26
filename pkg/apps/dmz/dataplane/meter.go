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

// tracked is a connection of a meter.
type tracked struct {
	owner
	// last what was summed of it already, seen when it last grew
	last sentineztransp.Stats
	seen time.Time
}

// meter sums the traffic of the connections per resource and protocol.
type meter struct {
	table flowTable
	now   func() time.Time

	mu    sync.Mutex
	flows map[sentineztransp.Flow]*tracked
	usage map[usageKey]sentineztransp.Stats
	// claimed the bytes counted before their connection was tracked
	claimed uint64
}

func newMeter(table flowTable, now func() time.Time) *meter {
	return &meter{
		table: table,
		now:   now,
		flows: make(map[sentineztransp.Flow]*tracked),
		usage: make(map[usageKey]sentineztransp.Stats),
	}
}

// track sums the traffic of flow for o from now on, with what it carried
// before it was tracked. The address of a closed connection may come back
// with another owner: what it carried stays with the first.
func (m *meter) track(flow sentineztransp.Flow, o owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if t, ok := m.flows[flow]; ok {
		return m.handOver(flow, t, o)
	}

	before, err := m.table.Track(flow)
	if err != nil {
		return err
	}

	m.claimed += before.BytesIn + before.BytesOut
	m.flows[flow] = &tracked{owner: o, seen: m.now()}
	m.add(usageKey{owner: o, proto: flow.Proto}, before)

	return nil
}

// handOver gives flow, tracked as t, to o.
func (m *meter) handOver(flow sentineztransp.Flow, t *tracked,
	o owner) error {
	if t.owner == o {
		return nil
	}

	stats, err := m.table.Lookup(flow)
	if err != nil {
		return err
	}

	m.grow(flow, t, stats)
	t.owner = o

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
			m.grow(flow, t, stats)
		}
	})
	if err != nil {
		return nil, err
	}

	usage := m.usage
	m.usage = make(map[usageKey]sentineztransp.Stats, len(usage))

	return usage, m.forgetIdle()
}

// forgetIdle stops counting the connections idle for _idleAfter.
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

// grow sums what flow carried since t.last.
func (m *meter) grow(flow sentineztransp.Flow, t *tracked,
	stats sentineztransp.Stats) {
	if stats == t.last {
		return
	}

	m.add(usageKey{owner: t.owner, proto: flow.Proto}, since(stats, t.last))
	t.last = stats
	t.seen = m.now()
}

func (m *meter) add(key usageKey, stats sentineztransp.Stats) {
	if stats == (sentineztransp.Stats{}) {
		return
	}

	sum := m.usage[key]
	sum.BytesIn += stats.BytesIn
	sum.BytesOut += stats.BytesOut
	sum.PacketsIn += stats.PacketsIn
	sum.PacketsOut += stats.PacketsOut
	m.usage[key] = sum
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
