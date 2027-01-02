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
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/cilium/ebpf"
	sentinezbpf "github.com/sentinez/bpf/sentinez"
	"github.com/sentinez/defense/szlimiter"
	"golang.org/x/sys/unix"
)

// FloodLimits what a source, an IPv4 address or an IPv6 /64, may send to the
// edge in a second; past it every packet of it is dropped for Ban. 0: no
// limit.
type FloodLimits struct {
	Packets     uint32
	Connections uint32 // a TCP SYN, or a QUIC Initial
	Ban         time.Duration
}

// BanCause the limit a source went past.
type BanCause uint32

// The causes: enum ban_cause of sz_security.h.
const (
	BanPackets BanCause = iota + 1
	BanConnections
)

// Ban is a source dropped for a flood.
type Ban struct {
	Source netip.Prefix
	Cause  BanCause
	// Id tells a ban of the source from the next one.
	Id           uint64
	Since, Until time.Time
	// Expired its packets are let in again.
	Expired bool
	// Dropped since the ban.
	Dropped Counter
}

// errCoversIPv4 an IPv6 network that has the IPv4 addresses too, as the maps
// have them.
var errCoversIPv4 = errors.New(
	"IPv6 network that covers ::ffff:0:0/96, all of IPv4")

// _mapped the IPv4 addresses, in the IPv6 form the keys have.
var _mapped = netip.MustParsePrefix("::ffff:0:0/96")

// CoversIPv4 whether network is of IPv6 and has all the IPv4 addresses too
// in the maps, as ::/64 has.
func CoversIPv4(network netip.Prefix) bool {
	return !network.Addr().Is4() && network.Overlaps(_mapped)
}

// Block drops the packets of network, until Unblock. The caller blocks a
// network once: again, its counter restarts. One that CoversIPv4 is refused.
func (ctx *Context) Block(network netip.Prefix) error {
	if CoversIPv4(network) {
		return fmt.Errorf("dmztransport: block %s: %w", network,
			errCoversIPv4)
	}

	key := prefixKeyOf(network)

	err := ctx.obj.Blocklist.Put(&key, &sentinezbpf.SzCounter{})
	if err != nil {
		return fmt.Errorf("dmztransport: block %s: %w", network, err)
	}

	return nil
}

// Unblock lifts the Block of network, and returns what it dropped: none when
// there is no such Block.
func (ctx *Context) Unblock(network netip.Prefix) (Counter, error) {
	var (
		key   = prefixKeyOf(network)
		value sentinezbpf.SzCounter
	)

	// a wider Block is looked up when network has none, but not deleted
	err := ctx.obj.Blocklist.Lookup(&key, &value)
	if err == nil {
		err = ctx.obj.Blocklist.Delete(&key)
	}

	if errors.Is(err, ebpf.ErrKeyNotExist) {
		return Counter{}, nil
	}

	if err != nil {
		return Counter{}, fmt.Errorf("dmztransport: unblock %s: %w",
			network, err)
	}

	return counterOf(value), nil
}

// Allow never drops the packets of network, whatever blocks it. One that
// CoversIPv4 is refused.
func (ctx *Context) Allow(network netip.Prefix) error {
	if CoversIPv4(network) {
		return fmt.Errorf("dmztransport: allow %s: %w", network,
			errCoversIPv4)
	}

	key := prefixKeyOf(network)

	if err := ctx.obj.Allowlist.Put(&key, uint8(1)); err != nil {
		return fmt.Errorf("dmztransport: allow %s: %w", network, err)
	}

	return nil
}

// Blocks calls visit with the networks of Block and what was dropped of
// each.
func (ctx *Context) Blocks(visit func(netip.Prefix, Counter)) error {
	var (
		key   sentinezbpf.SzPrefixKey
		value sentinezbpf.SzCounter
	)

	entries := ctx.obj.Blocklist.Iterate()
	for entries.Next(&key, &value) {
		visit(networkOf(key), counterOf(value))
	}

	if err := entries.Err(); err != nil {
		return fmt.Errorf("dmztransport: blocks: %w", err)
	}

	return nil
}

// Bans calls visit with the sources dropped for a flood, those expired
// included until Unban. One may come twice.
func (ctx *Context) Bans(visit func(Ban)) error {
	if ctx.flood.Packets == 0 && ctx.flood.Connections == 0 {
		return nil
	}

	now, err := monotonic()
	if err != nil {
		return err
	}

	err = eachBatch(ctx.obj.Bans,
		func(key sentinezbpf.SzSourceKey, value sentinezbpf.SzBan) {
			visit(ctx.banOf(key, value, now))
		})
	if err != nil {
		return fmt.Errorf("dmztransport: bans: %w", err)
	}

	return nil
}

func (ctx *Context) banOf(key sentinezbpf.SzSourceKey,
	value sentinezbpf.SzBan, now uint64) Ban {
	return Ban{
		Source:  SourceOf(netip.AddrFrom16(key.Addr)),
		Cause:   BanCause(value.Cause),
		Id:      value.Since,
		Since:   ctx.epoch.Add(time.Duration(value.Since)),
		Until:   ctx.epoch.Add(time.Duration(value.Until)),
		Expired: value.Until <= now,
		Dropped: droppedOf(value),
	}
}

// Unban lets the packets of source, a Ban.Source, in again, and returns what
// was dropped of it: none when it is not banned.
func (ctx *Context) Unban(source netip.Prefix) (Counter, error) {
	var (
		key   = sentinezbpf.SzSourceKey{Addr: source.Addr().As16()}
		value sentinezbpf.SzBan
	)

	err := ctx.obj.Bans.LookupAndDelete(&key, &value)
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return Counter{}, fmt.Errorf("dmztransport: unban %s: %w",
			source, err)
	}

	return droppedOf(value), nil
}

func counterOf(c sentinezbpf.SzCounter) Counter {
	return Counter{Packets: c.Packets, Bytes: c.Bytes}
}

// droppedOf what was dropped of a source since its ban.
func droppedOf(b sentinezbpf.SzBan) Counter {
	return Counter{Packets: b.Packets, Bytes: b.Bytes}
}

// SourceOf the source addr is of, the one the FloodLimits count.
func SourceOf(addr netip.Addr) netip.Prefix {
	addr = szlimiter.ClientAddr(addr)

	return netip.PrefixFrom(addr,
		min(addr.BitLen(), szlimiter.IPv6PrefixBits))
}

// _mappedBits the bits before an IPv4 address in its IPv6 form, which the
// keys have.
const _mappedBits = 96

func prefixKeyOf(network netip.Prefix) sentinezbpf.SzPrefixKey {
	bits := network.Bits()
	if network.Addr().Is4() {
		bits += _mappedBits
	}

	return sentinezbpf.SzPrefixKey{
		Prefixlen: uint32(bits),
		Addr:      network.Masked().Addr().As16(),
	}
}

func networkOf(key sentinezbpf.SzPrefixKey) netip.Prefix {
	addr, bits := netip.AddrFrom16(key.Addr), int(key.Prefixlen)
	if addr.Is4In6() && bits >= _mappedBits {
		return netip.PrefixFrom(addr.Unmap(), bits-_mappedBits)
	}

	return netip.PrefixFrom(addr, bits)
}

// monotonic the clock of the programs (bpf_ktime_get_ns), in nanoseconds.
func monotonic() (uint64, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return 0, fmt.Errorf("dmztransport: clock: %w", err)
	}

	return uint64(ts.Nano()), nil
}
