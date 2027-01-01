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

// Package blocklist holds the clients a namespace blocks, by namespace
// (the one the SNI resolves to) and client IP, so that the TLS handshake
// turns them away before any request is read: the clients its rate
// limiters block for a while, the IP ranges its secrules block, and the
// clients without a post-quantum key exchange if a secrule blocks them.
package blocklist

import (
	"hash/maphash"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sentinez/common/szsync"
	"github.com/sentinez/defense/szlimiter"
)

const (
	// _bits the size of the bitset: 2^20 bits, 128 KiB
	_bits = 1 << 20
	// _rebuildMillis how often, at most, Block drops the expired clients
	// and rebuilds the bitset without them
	_rebuildMillis = int64(time.Second / time.Millisecond)
)

// Blocklist the blocked clients of the namespaces. A bitset, indexed by a
// hash of the namespace and the client, says which ones may be blocked
// with one atomic load, the answer of nearly every handshake; the bit of
// a client is set only while it, or one sharing its bit, is blocked. The
// exact entries then tell, so that a client sharing the bit of a blocked
// one is not blocked. A reader takes no lock.
type Blocklist struct {
	seed maphash.Seed
	// bits replaced, not cleared, when rebuilt
	bits atomic.Pointer[bitset]
	// until when each client is blocked, unix millis; written under mu
	until *szsync.Map[key, int64]
	// ranges the IP ranges each namespace blocks
	ranges *szsync.Map[string, *prefixSet]
	// classical the namespaces blocking the clients without a
	// post-quantum key exchange
	classical *szsync.Map[string, struct{}]

	// mu orders the writers: a rebuild loses no bit set meanwhile
	mu sync.Mutex
	// rebuiltAt the last rebuild, unix millis; under mu
	rebuiltAt int64
}

// key a client of a namespace: an IPv4 address, or the /64 of an IPv6
// one, as szlimiter.ClientKey keys it.
type key struct {
	ns   string
	addr netip.Addr
}

type bitset [_bits / 64]atomic.Uint64

func New() *Blocklist {
	b := &Blocklist{
		seed:      maphash.MakeSeed(),
		until:     szsync.NewMap[key, int64](),
		ranges:    szsync.NewMap[string, *prefixSet](),
		classical: szsync.NewMap[string, struct{}](),
	}
	b.bits.Store(&bitset{})

	return b
}

// Block blocks the client clientKey, a key of szlimiter.ClientKey, in
// namespace ns until until. A key that is no client IP is ignored.
func (b *Blocklist) Block(ns, clientKey string, until time.Time) {
	if b == nil {
		return
	}

	addr, ok := parseClientKey(clientKey)
	if !ok {
		return
	}

	b.block(key{ns: ns, addr: addr}, until.UnixMilli(),
		time.Now().UnixMilli())
}

// Blocked reports whether the client at addr is blocked in namespace ns
// at now, by a limiter or by a range. It takes no lock.
func (b *Blocklist) Blocked(ns string, addr netip.Addr, now time.Time) bool {
	if b == nil || !addr.IsValid() {
		return false
	}

	return b.limited(ns, addr, now) || b.inRange(ns, addr)
}

// StoreRanges replaces the IP ranges namespace ns blocks with prefixes;
// none removes them.
func (b *Blocklist) StoreRanges(ns string, prefixes []netip.Prefix) {
	if b == nil {
		return
	}

	set := newPrefixSet(prefixes)
	if set == nil {
		b.ranges.Delete(ns)
		return
	}

	b.ranges.Store(ns, set)
}

// StoreClassical sets whether namespace ns blocks the clients without a
// post-quantum key exchange.
func (b *Blocklist) StoreClassical(ns string, blocked bool) {
	if b == nil {
		return
	}

	if !blocked {
		b.classical.Delete(ns)
		return
	}

	b.classical.Store(ns, struct{}{})
}

// BlocksClassical reports whether namespace ns blocks the clients without
// a post-quantum key exchange. It takes no lock.
func (b *Blocklist) BlocksClassical(ns string) bool {
	if b == nil {
		return false
	}

	_, ok := b.classical.Load(ns)

	return ok
}

// UnblockClients unblocks every client the limiters of namespace ns
// block; what its secrules block stays.
func (b *Blocklist) UnblockClients(ns string) {
	if b == nil {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.dropIf(func(k key, _ int64) bool { return k.ns == ns })
}

// limited reports whether a limiter of ns blocks the client at addr at
// now: the bit of the client is checked first, its entry only if set.
func (b *Blocklist) limited(ns string, addr netip.Addr, now time.Time) bool {
	k := key{ns: ns, addr: szlimiter.ClientAddr(addr)}
	if !b.bits.Load().has(b.bit(k)) {
		return false
	}

	until, ok := b.until.Load(k)

	return ok && now.UnixMilli() < until
}

// inRange reports whether addr is in a range ns blocks.
func (b *Blocklist) inRange(ns string, addr netip.Addr) bool {
	set, ok := b.ranges.Load(ns)

	return ok && set != nil && set.contains(addr.Unmap().WithZone(""))
}

// block k until untilMillis, first dropping the expired clients if the
// last rebuild is older than _rebuildMillis.
func (b *Blocklist) block(k key, untilMillis, nowMillis int64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if nowMillis-b.rebuiltAt >= _rebuildMillis {
		b.dropExpired(nowMillis)
	}

	// bit first: a reader that finds the entry finds its bit
	b.bits.Load().set(b.bit(k))
	if prev, ok := b.until.Load(k); !ok || prev < untilMillis {
		b.until.Store(k, untilMillis)
	}
}

// dropExpired removes the clients no longer blocked at nowMillis, and
// rebuilds the bitset if it did. Under mu.
func (b *Blocklist) dropExpired(nowMillis int64) {
	b.rebuiltAt = nowMillis
	b.dropIf(func(_ key, until int64) bool { return nowMillis >= until })
}

// dropIf removes the clients drop reports and, if there was any,
// rebuilds the bitset without them. Under mu, which Block holds too: no
// bit set meanwhile is lost.
func (b *Blocklist) dropIf(drop func(k key, untilMillis int64) bool) {
	var dropped []key
	b.until.Range(func(k key, until int64) bool {
		if drop(k, until) {
			dropped = append(dropped, k)
		}

		return true
	})

	if len(dropped) == 0 {
		return
	}

	bits := &bitset{}
	for _, k := range dropped {
		b.until.Delete(k)
	}

	b.until.Range(func(k key, _ int64) bool {
		bits.set(b.bit(k))
		return true
	})
	b.bits.Store(bits)
}

// bit the index of k in the bitset.
func (b *Blocklist) bit(k key) uint64 {
	return maphash.Comparable(b.seed, k) % _bits
}

func (s *bitset) set(i uint64) {
	s[i/64].Or(1 << (i % 64))
}

func (s *bitset) has(i uint64) bool {
	return s[i/64].Load()&(1<<(i%64)) != 0
}

// parseClientKey the client of a key of szlimiter.ClientKey: an IPv4
// address, or the /64 prefix of an IPv6 one.
func parseClientKey(clientKey string) (netip.Addr, bool) {
	if addr, err := netip.ParseAddr(clientKey); err == nil {
		return szlimiter.ClientAddr(addr), true
	}

	p, err := netip.ParsePrefix(clientKey)
	if err != nil || p.Bits() != szlimiter.IPv6PrefixBits {
		return netip.Addr{}, false
	}

	return p.Masked().Addr(), true
}
