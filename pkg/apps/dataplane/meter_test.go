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
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTable a flowTable the test carries traffic on.
type fakeTable struct {
	flows   map[dmztransport.Flow]dmztransport.Stats
	pending map[dmztransport.Flow]dmztransport.Stats
	err     error
	// max the most flows, 0: no limit
	max int
}

// errFull what a fakeTable of max flows answers Track.
var errFull = errors.New("full")

func newFakeTable() *fakeTable {
	return &fakeTable{
		flows:   make(map[dmztransport.Flow]dmztransport.Stats),
		pending: make(map[dmztransport.Flow]dmztransport.Stats),
	}
}

func (f *fakeTable) Track(flow dmztransport.Flow) (dmztransport.Stats,
	error) {
	if f.err != nil {
		return dmztransport.Stats{}, f.err
	}

	if f.max != 0 && len(f.flows) >= f.max {
		return dmztransport.Stats{}, errFull
	}

	before := f.pending[flow]
	delete(f.pending, flow)
	f.flows[flow] = dmztransport.Stats{}

	return before, nil
}

func (f *fakeTable) Lookup(flow dmztransport.Flow) (dmztransport.Stats,
	error) {
	return f.flows[flow], f.err
}

func (f *fakeTable) Untrack(flow dmztransport.Flow) error {
	delete(f.flows, flow)
	return f.err
}

func (f *fakeTable) Flows(
	visit func(dmztransport.Flow, dmztransport.Stats)) error {
	for flow, stats := range f.flows {
		visit(flow, stats)
	}

	return f.err
}

func (f *fakeTable) Pending(
	visit func(dmztransport.Flow, dmztransport.Stats)) error {
	for flow, stats := range f.pending {
		visit(flow, stats)
	}

	return f.err
}

func (f *fakeTable) Resume(flow dmztransport.Flow,
	stats dmztransport.Stats) error {
	f.pending[flow] = stats
	return f.err
}

// carry adds in and out bytes to flow, a packet each.
func (f *fakeTable) carry(flow dmztransport.Flow, in, out uint64) {
	table := f.flows
	if _, ok := table[flow]; !ok {
		table = f.pending
	}

	s := table[flow]
	s.BytesIn += in
	s.PacketsIn++
	s.BytesOut += out
	s.PacketsOut++
	table[flow] = s
}

// clock a time the test moves.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

var (
	_shop = owner{resourceId: "rsc_shop", tenantId: "tnt_1"}
	_blog = owner{resourceId: "rsc_blog", tenantId: "tnt_2"}

	_first  = flowFrom("203.0.113.2:1000", dmztransport.TCP)
	_second = flowFrom("203.0.113.3:1000", dmztransport.TCP)
	_quic   = flowFrom("203.0.113.2:1000", dmztransport.UDP)
)

func flowFrom(client string, proto uint8) dmztransport.Flow {
	return dmztransport.Flow{
		Client: netip.MustParseAddrPort(client), Proto: proto}
}

func newTestMeter() (*meter, *fakeTable, *clock) {
	table, c := newFakeTable(), &clock{at: time.Unix(1000, 0)}

	return newMeter(table, c.now), table, c
}

func collect(t *testing.T, m *meter) map[usageKey]dmztransport.Stats {
	t.Helper()

	usage, err := m.collect()
	require.NoError(t, err)

	return usage
}

func TestMeterSumsByResourceAndProtocol(t *testing.T) {
	m, table, _ := newTestMeter()
	for id, give := range map[uint64]struct {
		flow  dmztransport.Flow
		owner owner
	}{1: {_first, _shop}, 2: {_second, _shop}, 3: {_quic, _blog}} {
		require.NoError(t, m.track(id, give.flow, give.owner))
		table.carry(give.flow, 10, 100)
	}

	assert.Equal(t, map[usageKey]dmztransport.Stats{
		{_shop, dmztransport.TCP}: {BytesIn: 20, BytesOut: 200,
			PacketsIn: 2, PacketsOut: 2},
		{_blog, dmztransport.UDP}: {BytesIn: 10, BytesOut: 100,
			PacketsIn: 1, PacketsOut: 1},
	}, collect(t, m))
}

func TestMeterCollectsEachByteOnce(t *testing.T) {
	m, table, _ := newTestMeter()
	table.carry(_first, 1, 2) // the handshake, before the edge tells of it
	require.NoError(t, m.track(1, _first, _shop))
	require.NoError(t, m.track(1, _first, _shop), "told again")
	table.carry(_first, 10, 100)

	key := usageKey{_shop, dmztransport.TCP}
	assert.EqualValues(t, 11, collect(t, m)[key].BytesIn)
	assert.Empty(t, collect(t, m), "nothing since")
	assert.EqualValues(t, 3, m.claimedBytes())

	table.carry(_first, 5, 50)
	assert.EqualValues(t, 50, collect(t, m)[key].BytesOut)
}

func TestMeterHandsOverReusedAddress(t *testing.T) {
	m, table, _ := newTestMeter()
	require.NoError(t, m.track(1, _first, _shop))
	table.carry(_first, 10, 100)
	require.NoError(t, m.track(2, _first, _blog))
	table.carry(_first, 1, 2)

	usage := collect(t, m)

	assert.EqualValues(t, 10,
		usage[usageKey{_shop, dmztransport.TCP}].BytesIn)
	assert.EqualValues(t, 1,
		usage[usageKey{_blog, dmztransport.TCP}].BytesIn)
}

func TestMeterForgetsIdleConnections(t *testing.T) {
	m, table, c := newTestMeter()
	require.NoError(t, m.track(1, _first, _shop))
	require.NoError(t, m.track(2, _second, _shop))

	c.at = c.at.Add(_idleAfter - time.Second)
	table.carry(_second, 1, 1)
	collect(t, m)
	assert.Len(t, table.flows, 2)

	c.at = c.at.Add(time.Second)
	collect(t, m)
	assert.NotContains(t, table.flows, _first)
	assert.Contains(t, table.flows, _second)
	assert.NotContains(t, m.conns, uint64(1))
	assert.Contains(t, m.conns, uint64(2))
}

// A QUIC connection whose client moves to another network stays one
// connection: what comes from both addresses, before and after the edge
// tells the new one, is its own.
func TestMeterFollowsMovedConnection(t *testing.T) {
	m, table, c := newTestMeter()
	moved := flowFrom("198.51.100.7:4000", dmztransport.UDP)
	key := usageKey{_shop, dmztransport.UDP}

	require.NoError(t, m.track(7, _quic, _shop))
	table.carry(_quic, 10, 100)
	table.carry(moved, 1, 2) // not told yet
	require.NoError(t, m.track(7, moved, _shop))
	table.carry(moved, 20, 200)
	table.carry(_quic, 3, 0) // late

	assert.Equal(t, map[usageKey]dmztransport.Stats{
		key: {BytesIn: 34, BytesOut: 302, PacketsIn: 4, PacketsOut: 4},
	}, collect(t, m))
	assert.Len(t, m.conns, 1)

	c.at = c.at.Add(_idleAfter)
	table.carry(moved, 5, 0)
	assert.EqualValues(t, 5, collect(t, m)[key].BytesIn)
	assert.NotContains(t, table.flows, _quic, "the old address")
	assert.Contains(t, m.conns, uint64(7))

	c.at = c.at.Add(_idleAfter)
	collect(t, m)
	assert.Empty(t, m.conns)
}

// A connection the edge closed leaves its address once the kernel sent its
// last bytes: whoever has it next is not counted in it.
func TestMeterForgetsClosedConnections(t *testing.T) {
	tests := []struct {
		name string
		// giveBusy packets go on, of another connection no edge tells
		giveBusy bool
		want     time.Duration
	}{
		{"quiet", false, 20 * time.Second},
		{"address in use", true, _idleAfter},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, table, c := newTestMeter()
			key := usageKey{_shop, dmztransport.TCP}
			require.NoError(t, m.track(1, _first, _shop))
			table.carry(_first, 10, 100)
			m.end(1)
			m.end(2) // not known

			closed := c.at
			table.carry(_first, 0, 50) // what the kernel still had
			assert.EqualValues(t, 150, collect(t, m)[key].BytesOut)

			for len(table.flows) != 0 && c.at.Sub(closed) < time.Hour {
				c.at = c.at.Add(_period)
				if tt.giveBusy {
					table.carry(_first, 1, 1)
				}
				collect(t, m)
			}

			assert.LessOrEqual(t, c.at.Sub(closed), tt.want)
			assert.Empty(t, m.conns)

			table.carry(_first, 1, 1_000_000)
			assert.Empty(t, collect(t, m))
		})
	}
}

// The end of a connection whose address another one has already leaves it to
// that one.
func TestMeterEndsHandedOverConnection(t *testing.T) {
	m, table, c := newTestMeter()
	require.NoError(t, m.track(1, _first, _shop))
	require.NoError(t, m.track(2, _first, _blog))
	m.end(1)

	c.at = c.at.Add(time.Minute)
	collect(t, m)
	table.carry(_first, 10, 100)

	assert.EqualValues(t, 100,
		collect(t, m)[usageKey{_blog, dmztransport.TCP}].BytesOut)
	assert.NotContains(t, m.conns, uint64(1))
}

// A connection told while the table is full is counted once there is room,
// with what it carried meanwhile; one that closed by then takes none.
func TestMeterCountsRefusedOnceThereIsRoom(t *testing.T) {
	m, table, c := newTestMeter()
	table.max = 1
	third := flowFrom("203.0.113.4:1000", dmztransport.TCP)
	require.NoError(t, m.track(1, _first, _shop))
	require.ErrorIs(t, m.track(2, _second, _blog), errFull)
	require.ErrorIs(t, m.track(3, third, _shop), errFull)
	table.carry(_second, 10, 100)

	c.at = c.at.Add(_period)
	assert.Empty(t, collect(t, m), "full")
	assert.Len(t, m.waiting, 2)

	m.end(1)
	m.end(3)
	c.at = c.at.Add(_period)
	assert.Equal(t, map[usageKey]dmztransport.Stats{
		{_blog, dmztransport.TCP}: {BytesIn: 10, BytesOut: 100,
			PacketsIn: 1, PacketsOut: 1},
	}, collect(t, m))
	assert.Empty(t, m.waiting)

	table.carry(_second, 1, 2)
	assert.EqualValues(t, 2,
		collect(t, m)[usageKey{_blog, dmztransport.TCP}].BytesOut)
	assert.Len(t, m.conns, 1)
}

// The address of a connection that waits may come back with another one.
func TestMeterRefusedAddressOfAnother(t *testing.T) {
	m, table, _ := newTestMeter()
	table.max = 1
	require.NoError(t, m.track(1, _first, _shop))
	require.ErrorIs(t, m.track(2, _second, _shop), errFull)
	require.ErrorIs(t, m.track(3, _second, _blog), errFull)
	collect(t, m)
	assert.NotContains(t, m.conns, uint64(2))

	table.max = 2
	collect(t, m)
	assert.Equal(t, _blog, m.flows[_second].conn.owner)
	assert.Empty(t, m.waiting)
}

func TestMeterKeepsTrafficOfFailedCollect(t *testing.T) {
	m, table, _ := newTestMeter()
	require.NoError(t, m.track(1, _first, _shop))
	table.carry(_first, 10, 100)

	table.err = errors.New("no map")
	_, err := m.collect()
	require.Error(t, err)

	table.err = nil
	assert.EqualValues(t, 10,
		collect(t, m)[usageKey{_shop, dmztransport.TCP}].BytesIn)
}
