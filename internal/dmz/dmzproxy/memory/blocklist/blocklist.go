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

// Package blocklist holds the clients a namespace turns away in the TLS
// handshake, before any request is read: the ones its rate limiters block
// for a while (Clients), and the IP ranges its secrules block (Ranges).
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
	// _bits the size of the bitset: 2^16 bits, 8 KiB
	_bits = 1 << 16
	// _rebuildMillis how often, at most, Block drops the expired clients
	// and rebuilds the bitset without them
	_rebuildMillis = int64(time.Second / time.Millisecond)
)

// Clients the clients the limiters of a namespace block: an IPv4 address,
// or the /64 of an IPv6 one, as szlimiter.ClientKey keys them. A bitset,
// indexed by a hash of the client, says which ones may be blocked with one
// atomic load, the answer of nearly every handshake; the bit of a client is
// set only while it, or one sharing its bit, is blocked. The exact entries
// then tell, so that a client sharing the bit of a blocked one is not
// blocked. A reader takes no lock. A nil Clients blocks none.
type Clients struct {
	seed maphash.Seed
	// bits nil until a first client is blocked, then replaced, not
	// cleared, when rebuilt
	bits atomic.Pointer[bitset]
	// until when each client is blocked, unix millis; written under mu
	until *szsync.Map[netip.Addr, int64]

	// mu orders the writers: a rebuild loses no bit set meanwhile
	mu sync.Mutex
	// rebuiltAt the last rebuild, unix millis; under mu
	rebuiltAt int64
}

type bitset [_bits / 64]atomic.Uint64

// NewClients a Clients blocking none.
func NewClients() *Clients {
	return &Clients{
		seed:  maphash.MakeSeed(),
		until: szsync.NewMap[netip.Addr, int64](),
	}
}

// Block blocks the client clientKey, a key of szlimiter.ClientKey, until
// until. A key that is no client IP is ignored.
func (c *Clients) Block(clientKey string, until time.Time) {
	if c == nil {
		return
	}

	addr, ok := parseClientKey(clientKey)
	if !ok {
		return
	}

	c.block(addr, until.UnixMilli(), time.Now().UnixMilli())
}

// Blocked reports whether the client at addr is blocked at now: its bit is
// checked first, its entry only if set. It takes no lock.
func (c *Clients) Blocked(addr netip.Addr, now time.Time) bool {
	if c == nil || !addr.IsValid() {
		return false
	}

	bits := c.bits.Load()
	if bits == nil {
		return false
	}

	addr = szlimiter.ClientAddr(addr)
	if !bits.has(c.bit(addr)) {
		return false
	}

	until, ok := c.until.Load(addr)

	return ok && now.UnixMilli() < until
}

// block addr until untilMillis, first dropping the expired clients if the
// last rebuild is older than _rebuildMillis.
func (c *Clients) block(addr netip.Addr, untilMillis, nowMillis int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.bits.Load() == nil {
		c.bits.Store(&bitset{})
	}

	if nowMillis-c.rebuiltAt >= _rebuildMillis {
		c.dropExpired(nowMillis)
	}

	// bit first: a reader that finds the entry finds its bit
	c.bits.Load().set(c.bit(addr))
	if prev, ok := c.until.Load(addr); !ok || prev < untilMillis {
		c.until.Store(addr, untilMillis)
	}
}

// dropExpired removes the clients no longer blocked at nowMillis and, if
// there was any, rebuilds the bitset without them. Under mu, which Block
// holds too: no bit set meanwhile is lost.
func (c *Clients) dropExpired(nowMillis int64) {
	c.rebuiltAt = nowMillis

	bits, dropped := &bitset{}, false
	c.until.Range(func(addr netip.Addr, until int64) bool {
		if nowMillis >= until {
			c.until.Delete(addr)
			dropped = true

			return true
		}

		bits.set(c.bit(addr))

		return true
	})

	if dropped {
		c.bits.Store(bits)
	}
}

// bit the index of addr in the bitset.
func (c *Clients) bit(addr netip.Addr) uint64 {
	return maphash.Comparable(c.seed, addr) % _bits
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
