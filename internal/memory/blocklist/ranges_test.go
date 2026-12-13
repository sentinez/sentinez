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
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBlockedRanges(t *testing.T) {
	b := New()
	b.StoreRanges("ns", parsePrefixes("10.0.0.0/8", "192.0.2.7/32",
		"2001:db8:1::/48"))

	tests := []struct {
		name     string
		giveNs   string
		giveAddr string
		want     bool
	}{
		{name: "in cidr", giveNs: "ns", giveAddr: "10.200.1.1", want: true},
		{name: "address", giveNs: "ns", giveAddr: "192.0.2.7", want: true},
		{name: "mapped", giveNs: "ns", giveAddr: "::ffff:10.0.0.1",
			want: true},
		{name: "ipv6 /48", giveNs: "ns", giveAddr: "2001:db8:1:ff::1",
			want: true},
		{name: "ipv6 zone", giveNs: "ns", giveAddr: "2001:db8:1::1%eth0",
			want: true},
		{name: "outside", giveNs: "ns", giveAddr: "192.0.2.8"},
		{name: "ipv6 outside", giveNs: "ns", giveAddr: "2001:db8:2::1"},
		{name: "other namespace", giveNs: "other", giveAddr: "10.0.0.1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.giveAddr)
			assert.Equal(t, tt.want,
				b.Blocked(tt.giveNs, addr, time.Now()))
		})
	}
}

func TestStoreRangesReplaces(t *testing.T) {
	addr := netip.MustParseAddr("10.0.0.1")
	b := New()
	b.StoreRanges("ns", parsePrefixes("10.0.0.0/8"))

	b.StoreRanges("ns", nil)

	assert.False(t, b.Blocked("ns", addr, time.Now()))
}

func TestUnblockClientsKeepsRanges(t *testing.T) {
	addr := netip.MustParseAddr("10.0.0.1")
	b := New()
	b.StoreRanges("ns", parsePrefixes("10.0.0.0/8"))

	b.UnblockClients("ns")

	assert.True(t, b.Blocked("ns", addr, time.Now()))
}

func TestBlockedRangesNoAlloc(t *testing.T) {
	now := time.Now()
	b := New()
	b.StoreRanges("ns", parsePrefixes("10.0.0.0/8", "2001:db8::/32"))
	addrs := []netip.Addr{
		netip.MustParseAddr("10.0.0.1"),
		netip.MustParseAddr("192.0.2.1"),
		netip.MustParseAddr("2001:db8::1"),
	}

	allocs := testing.AllocsPerRun(100, func() {
		for _, a := range addrs {
			b.Blocked("ns", a, now)
		}
	})

	assert.Zero(t, allocs)
}

func BenchmarkBlockedRanges(b *testing.B) {
	now := time.Now()
	list := New()
	// 1000 ranges of 3 lengths
	var prefixes []netip.Prefix
	for i := range 1000 {
		bits := []int{32, 24, 16}[i%3]
		s := "10." + strconv.Itoa(i/256) + "." + strconv.Itoa(i%256) + ".0/" +
			strconv.Itoa(bits)
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}
	list.StoreRanges("ns", prefixes)
	addr := netip.MustParseAddr("192.0.2.1")

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			list.Blocked("ns", addr, now)
		}
	})
}

func parsePrefixes(list ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}

	return prefixes
}
