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

package blocklist

import (
	"net/netip"
	"testing"
	"time"

	"github.com/sentinez/core/modules/szlimiter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:funlen
func TestBlocked(t *testing.T) {
	now := time.Now()
	b := New()
	b.Block("ns", szlimiter.ClientKey("192.0.2.1"), now.Add(time.Minute))
	b.Block("ns", szlimiter.ClientKey("2001:db8:1:2::1"),
		now.Add(time.Minute))

	tests := []struct {
		name     string
		giveNs   string
		giveAddr string
		giveAt   time.Time
		want     bool
	}{
		{name: "blocked", giveNs: "ns", giveAddr: "192.0.2.1",
			giveAt: now, want: true},
		{name: "ipv4 mapped", giveNs: "ns", giveAddr: "::ffff:192.0.2.1",
			giveAt: now, want: true},
		{name: "same /64", giveNs: "ns", giveAddr: "2001:db8:1:2::9",
			giveAt: now, want: true},
		{name: "same /64 with zone", giveNs: "ns",
			giveAddr: "2001:db8:1:2::9%eth0", giveAt: now, want: true},
		{name: "other /64", giveNs: "ns", giveAddr: "2001:db8:1:3::1",
			giveAt: now},
		{name: "other client", giveNs: "ns", giveAddr: "192.0.2.2",
			giveAt: now},
		{name: "other namespace", giveNs: "other", giveAddr: "192.0.2.1",
			giveAt: now},
		{name: "expired", giveNs: "ns", giveAddr: "192.0.2.1",
			giveAt: now.Add(time.Minute)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.giveAddr)
			assert.Equal(t, tt.want, b.Blocked(tt.giveNs, addr, tt.giveAt))
		})
	}
}

func TestBlockedSharedBit(t *testing.T) {
	now := time.Now()
	b := New()
	b.Block("ns", "192.0.2.1", now.Add(time.Minute))

	// another client hashed to a set bit
	innocent := key{ns: "ns", addr: netip.MustParseAddr("192.0.2.2")}
	b.bits.Load().set(b.bit(innocent))

	assert.False(t, b.Blocked("ns", innocent.addr, now))
}

func TestBlockDropsExpired(t *testing.T) {
	nowMillis := time.Now().UnixMilli()
	b := New()
	gone := key{ns: "ns", addr: netip.MustParseAddr("192.0.2.1")}
	kept := key{ns: "ns", addr: netip.MustParseAddr("192.0.2.2")}

	b.block(gone, nowMillis+10, nowMillis)
	b.block(kept, nowMillis+_rebuildMillis*10, nowMillis)
	require.True(t, b.bits.Load().has(b.bit(gone)))

	// past the rebuild interval: gone expired, its bit is cleared
	later := key{ns: "ns", addr: netip.MustParseAddr("192.0.2.3")}
	b.block(later, nowMillis+_rebuildMillis*10, nowMillis+_rebuildMillis)

	_, ok := b.until.Load(gone)
	assert.False(t, ok)
	_, ok = b.until.Load(kept)
	assert.True(t, ok)
	assert.Equal(t, b.bit(gone) == b.bit(kept) || b.bit(gone) == b.bit(later),
		b.bits.Load().has(b.bit(gone)))
	assert.True(t, b.bits.Load().has(b.bit(kept)))
}

func TestUnblockClients(t *testing.T) {
	now := time.Now()
	addr := netip.MustParseAddr("192.0.2.1")
	b := New()
	b.Block("a", "192.0.2.1", now.Add(time.Minute))
	b.Block("b", "192.0.2.1", now.Add(time.Minute))

	b.UnblockClients("a")

	assert.False(t, b.Blocked("a", addr, now))
	assert.True(t, b.Blocked("b", addr, now))
}

func TestBlockIgnoresNotAnIP(t *testing.T) {
	b := New()
	b.Block("ns", "unknown", time.Now().Add(time.Minute))

	assert.Empty(t, b.until.Keys())
}

func TestNil(t *testing.T) {
	var b *Blocklist
	b.Block("ns", "192.0.2.1", time.Now().Add(time.Minute))
	b.UnblockClients("ns")
	b.StoreRanges("ns", []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})

	assert.False(t, b.Blocked("ns", netip.MustParseAddr("192.0.2.1"),
		time.Now()))
}

func TestBlockedNoAlloc(t *testing.T) {
	now := time.Now()
	b := New()
	b.Block("ns", "192.0.2.1", now.Add(time.Minute))
	addr := netip.MustParseAddr("192.0.2.2")

	allocs := testing.AllocsPerRun(100, func() {
		b.Blocked("ns", addr, now)
	})

	assert.Zero(t, allocs)
}

func BenchmarkBlocked(b *testing.B) {
	now := time.Now()
	list := New()
	list.Block("ns", "192.0.2.1", now.Add(time.Hour))

	tests := []struct {
		name     string
		giveAddr string
	}{
		{name: "not blocked", giveAddr: "192.0.2.2"},
		{name: "blocked", giveAddr: "192.0.2.1"},
	}

	for _, tt := range tests {
		addr := netip.MustParseAddr(tt.giveAddr)
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					list.Blocked("ns", addr, now)
				}
			})
		})
	}
}
