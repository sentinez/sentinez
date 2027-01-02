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

package dmztransport

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"

	"github.com/cilium/ebpf"
	sentinezbpf "github.com/sentinez/bpf/sentinez"
	"golang.org/x/sys/unix"
)

// _batch the entries of a map read at once.
const _batch = 4096

// Protocols of a Flow.
const (
	TCP uint8 = unix.IPPROTO_TCP
	UDP uint8 = unix.IPPROTO_UDP
)

// Flow is a connection to the edge, by the end of its client.
type Flow struct {
	Client netip.AddrPort
	Proto  uint8 // TCP or UDP
}

// Stats is what a connection carried: its IP packets, headers included,
// from (In) and to (Out) the client.
type Stats struct {
	BytesIn, BytesOut, PacketsIn, PacketsOut uint64
}

// Counter is a number of packets and their bytes.
type Counter struct {
	Packets, Bytes uint64
}

// Track counts the packets of flow on their own, until Untrack, and returns
// what it carried so far without being tracked, unless it is idle since
// Options.IdleAfter. Tracked already, it keeps its Stats.
func (ctx *Context) Track(flow Flow) (Stats, error) {
	key := keyOf(flow)

	// flows first: the packets of the meantime are counted in either map,
	// and pending is emptied once none goes to it anymore
	err := ctx.obj.Flows.Update(&key, &sentinezbpf.SzFlowStats{},
		ebpf.UpdateNoExist)
	if errors.Is(err, ebpf.ErrKeyExist) {
		return Stats{}, nil
	}

	if err != nil {
		return Stats{}, fmt.Errorf("dmztransport: track %s: %w",
			flow.Client, err)
	}

	before, err := ctx.takePending(&key)
	if err != nil {
		return Stats{}, fmt.Errorf("dmztransport: pending %s: %w",
			flow.Client, err)
	}

	return before, nil
}

// takePending removes the pending Stats of key and returns them, none when
// they are of a closed connection.
func (ctx *Context) takePending(key *sentinezbpf.SzFlowKey) (Stats, error) {
	var before sentinezbpf.SzPendingFlow

	err := ctx.obj.Pending.LookupAndDelete(key, &before)
	if errors.Is(err, ebpf.ErrKeyNotExist) {
		return Stats{}, nil
	}

	if err != nil {
		return Stats{}, err
	}

	now, err := monotonic()
	if err != nil || ctx.idle(before, now) {
		return Stats{}, err
	}

	return statsOf(before.Stats), nil
}

// idle whether p carried nothing for Options.IdleAfter at now. Its last
// packet may be after now.
func (ctx *Context) idle(p sentinezbpf.SzPendingFlow, now uint64) bool {
	return int64(now-p.Last) >= int64(ctx.idleAfter)
}

// Lookup the Stats of flow since it is tracked, none when it is not.
func (ctx *Context) Lookup(flow Flow) (Stats, error) {
	var (
		key   = keyOf(flow)
		value sentinezbpf.SzFlowStats
	)

	err := ctx.obj.Flows.Lookup(&key, &value)
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return Stats{}, fmt.Errorf("dmztransport: lookup %s: %w",
			flow.Client, err)
	}

	return statsOf(value), nil
}

// Untrack stops counting flow on its own.
func (ctx *Context) Untrack(flow Flow) error {
	key := keyOf(flow)

	err := ctx.obj.Flows.Delete(&key)
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("dmztransport: untrack %s: %w",
			flow.Client, err)
	}

	return nil
}

// Flows calls visit with the Stats of the tracked flows, since each is. A
// flow may come twice.
func (ctx *Context) Flows(visit func(Flow, Stats)) error {
	err := eachBatch(ctx.obj.Flows,
		func(key sentinezbpf.SzFlowKey, value sentinezbpf.SzFlowStats) {
			visit(flowOf(key), statsOf(value))
		})
	if err != nil {
		return fmt.Errorf("dmztransport: flows: %w", err)
	}

	return nil
}

// Pending calls visit with the Stats of the flows that are not tracked, what
// Track would return of them. A flow may come twice.
func (ctx *Context) Pending(visit func(Flow, Stats)) error {
	now, err := monotonic()
	if err != nil {
		return err
	}

	err = eachBatch(ctx.obj.Pending,
		func(key sentinezbpf.SzFlowKey, value sentinezbpf.SzPendingFlow) {
			if !ctx.idle(value, now) {
				visit(flowOf(key), statsOf(value.Stats))
			}
		})
	if err != nil {
		return fmt.Errorf("dmztransport: pending: %w", err)
	}

	return nil
}

// Resume has flow start with stats, what Pending told of it in another
// Context. Call it before Attach: it replaces what flow carried since.
func (ctx *Context) Resume(flow Flow, stats Stats) error {
	now, err := monotonic()
	if err != nil {
		return err
	}

	key := keyOf(flow)
	value := sentinezbpf.SzPendingFlow{
		Stats: sentinezbpf.SzFlowStats{
			BytesIn: stats.BytesIn, BytesOut: stats.BytesOut,
			PacketsIn: stats.PacketsIn, PacketsOut: stats.PacketsOut,
		},
		Last: now,
	}

	if err := ctx.obj.Pending.Put(&key, &value); err != nil {
		return fmt.Errorf("dmztransport: resume %s: %w",
			flow.Client, err)
	}

	ctx.resumed.Packets += stats.PacketsIn + stats.PacketsOut
	ctx.resumed.Bytes += stats.BytesIn + stats.BytesOut

	return nil
}

// eachBatch calls visit with the entries of a hash map, read by batches. One
// may come twice when the map changes meanwhile.
func eachBatch[K, V any](m *ebpf.Map, visit func(K, V)) error {
	var (
		cursor ebpf.MapBatchCursor
		keys   = make([]K, _batch)
		values = make([]V, _batch)
	)

	for {
		n, err := m.BatchLookup(&cursor, keys, values, nil)
		done := errors.Is(err, ebpf.ErrKeyNotExist)
		if err != nil && !done {
			return err
		}

		for i := range n {
			visit(keys[i], values[i])
		}

		if done {
			return nil
		}
	}
}

// Dropped the packets of the blocked networks and the banned sources.
func (ctx *Context) Dropped() (Counter, error) {
	return ctx.counter(_counterDropped)
}

// Untracked the packets between the clients and the edge seen while their
// flow was not tracked, those Track returned and those of Resume included.
func (ctx *Context) Untracked() (Counter, error) {
	total, err := ctx.counter(_counterUntracked)
	total.Packets += ctx.resumed.Packets
	total.Bytes += ctx.resumed.Bytes

	return total, err
}

// The indexes of the counters map: enum counter_index of sz_helper.h.
const (
	_counterDropped uint32 = iota
	_counterUntracked
)

// counter the counter of index, summed over the CPUs.
func (ctx *Context) counter(index uint32) (Counter, error) {
	var perCPU []sentinezbpf.SzCounter
	if err := ctx.obj.Counters.Lookup(&index, &perCPU); err != nil {
		return Counter{}, fmt.Errorf("dmztransport: counter %d: %w",
			index, err)
	}

	var total Counter
	for _, c := range perCPU {
		total.Packets += c.Packets
		total.Bytes += c.Bytes
	}

	return total, nil
}

// keyOf the key of flow in the maps: IPv4 as IPv4-mapped IPv6, the port in
// network byte order.
func keyOf(flow Flow) sentinezbpf.SzFlowKey {
	port := flow.Client.Port()

	return sentinezbpf.SzFlowKey{
		Addr:  flow.Client.Addr().As16(),
		Port:  binary.NativeEndian.Uint16([]byte{byte(port >> 8), byte(port)}),
		Proto: flow.Proto,
	}
}

func flowOf(key sentinezbpf.SzFlowKey) Flow {
	var port [2]byte
	binary.NativeEndian.PutUint16(port[:], key.Port)

	return Flow{
		Client: netip.AddrPortFrom(netip.AddrFrom16(key.Addr).Unmap(),
			binary.BigEndian.Uint16(port[:])),
		Proto: key.Proto,
	}
}

func statsOf(s sentinezbpf.SzFlowStats) Stats {
	return Stats{
		BytesIn: s.BytesIn, BytesOut: s.BytesOut,
		PacketsIn: s.PacketsIn, PacketsOut: s.PacketsOut,
	}
}
