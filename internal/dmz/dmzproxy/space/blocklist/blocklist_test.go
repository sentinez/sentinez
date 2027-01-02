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

	"github.com/sentinez/defense/szlimiter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:funlen
func TestBlocked(t *testing.T) {
	now := time.Now()
	c := NewClients()
	c.Block(szlimiter.ClientKey("192.0.2.1"), now.Add(time.Minute))
	c.Block(szlimiter.ClientKey("2001:db8:1:2::1"), now.Add(time.Minute))

	tests := []struct {
		name     string
		giveAddr string
		giveAt   time.Time
		want     bool
	}{
		{name: "blocked", giveAddr: "192.0.2.1",
			giveAt: now, want: true},
		{name: "ipv4 mapped", giveAddr: "::ffff:192.0.2.1",
			giveAt: now, want: true},
		{name: "same /64", giveAddr: "2001:db8:1:2::9",
			giveAt: now, want: true},
		{name: "same /64 with zone", giveAddr: "2001:db8:1:2::9%eth0",
			giveAt: now, want: true},
		{name: "other /64", giveAddr: "2001:db8:1:3::1",
			giveAt: now},
		{name: "other client", giveAddr: "192.0.2.2",
			giveAt: now},
		{name: "expired", giveAddr: "192.0.2.1",
			giveAt: now.Add(time.Minute)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.giveAddr)
			assert.Equal(t, tt.want, c.Blocked(addr, tt.giveAt))
		})
	}
}

func TestBlockedSharedBit(t *testing.T) {
	now := time.Now()
	c := NewClients()
	c.Block("192.0.2.1", now.Add(time.Minute))

	// another client hashed to a set bit
	innocent := netip.MustParseAddr("192.0.2.2")
	c.bits.Load().set(c.bit(innocent))

	assert.False(t, c.Blocked(innocent, now))
}

func TestBlockDropsExpired(t *testing.T) {
	nowMillis := time.Now().UnixMilli()
	c := NewClients()
	gone := netip.MustParseAddr("192.0.2.1")
	kept := netip.MustParseAddr("192.0.2.2")

	c.block(gone, nowMillis+10, nowMillis)
	c.block(kept, nowMillis+_rebuildMillis*10, nowMillis)
	require.True(t, c.bits.Load().has(c.bit(gone)))

	// past the rebuild interval: gone expired, its bit is cleared
	later := netip.MustParseAddr("192.0.2.3")
	c.block(later, nowMillis+_rebuildMillis*10, nowMillis+_rebuildMillis)

	_, ok := c.until.Load(gone)
	assert.False(t, ok)
	_, ok = c.until.Load(kept)
	assert.True(t, ok)
	assert.Equal(t, c.bit(gone) == c.bit(kept) || c.bit(gone) == c.bit(later),
		c.bits.Load().has(c.bit(gone)))
	assert.True(t, c.bits.Load().has(c.bit(kept)))
}

func TestBlockIgnoresNotAnIP(t *testing.T) {
	c := NewClients()
	c.Block("unknown", time.Now().Add(time.Minute))

	assert.Empty(t, c.until.Keys())
}

func TestNil(t *testing.T) {
	addr := netip.MustParseAddr("192.0.2.1")
	var c *Clients
	c.Block("192.0.2.1", time.Now().Add(time.Minute))

	assert.False(t, c.Blocked(addr, time.Now()))
	assert.False(t, (*Ranges)(nil).Contains(addr))
}

// TestNoBitsUntilAClientIsBlocked a namespace blocking no client, as most,
// costs no bitset.
func TestNoBitsUntilAClientIsBlocked(t *testing.T) {
	c := NewClients()
	require.False(t, c.Blocked(netip.MustParseAddr("192.0.2.1"), time.Now()))
	assert.Nil(t, c.bits.Load())

	c.Block("192.0.2.1", time.Now().Add(time.Minute))

	assert.NotNil(t, c.bits.Load())
}

func TestBlockedNoAlloc(t *testing.T) {
	now := time.Now()
	c := NewClients()
	c.Block("192.0.2.1", now.Add(time.Minute))
	addr := netip.MustParseAddr("192.0.2.2")

	allocs := testing.AllocsPerRun(100, func() {
		c.Blocked(addr, now)
	})

	assert.Zero(t, allocs)
}

func BenchmarkBlocked(b *testing.B) {
	now := time.Now()
	list := NewClients()
	list.Block("192.0.2.1", now.Add(time.Hour))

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
					list.Blocked(addr, now)
				}
			})
		})
	}
}
