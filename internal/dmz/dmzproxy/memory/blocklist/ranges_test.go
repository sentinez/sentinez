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

	"github.com/stretchr/testify/assert"
)

func TestContains(t *testing.T) {
	r := NewRanges(parsePrefixes("10.0.0.0/8", "192.0.2.7/32",
		"2001:db8:1::/48"))

	tests := []struct {
		name     string
		giveAddr string
		want     bool
	}{
		{name: "in cidr", giveAddr: "10.200.1.1", want: true},
		{name: "address", giveAddr: "192.0.2.7", want: true},
		{name: "mapped", giveAddr: "::ffff:10.0.0.1",
			want: true},
		{name: "ipv6 /48", giveAddr: "2001:db8:1:ff::1",
			want: true},
		{name: "ipv6 zone", giveAddr: "2001:db8:1::1%eth0",
			want: true},
		{name: "outside", giveAddr: "192.0.2.8"},
		{name: "ipv6 outside", giveAddr: "2001:db8:2::1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.giveAddr)
			assert.Equal(t, tt.want, r.Contains(addr))
		})
	}
}

func TestNewRangesNone(t *testing.T) {
	r := NewRanges(nil)

	assert.Nil(t, r)
	assert.False(t, r.Contains(netip.MustParseAddr("10.0.0.1")))
	assert.False(t, NewRanges(parsePrefixes("::/0")).Contains(netip.Addr{}))
}

func TestContainsNoAlloc(t *testing.T) {
	r := NewRanges(parsePrefixes("10.0.0.0/8", "2001:db8::/32"))
	addrs := []netip.Addr{
		netip.MustParseAddr("10.0.0.1"),
		netip.MustParseAddr("192.0.2.1"),
		netip.MustParseAddr("2001:db8::1"),
	}

	allocs := testing.AllocsPerRun(100, func() {
		for _, a := range addrs {
			r.Contains(a)
		}
	})

	assert.Zero(t, allocs)
}

func BenchmarkContains(b *testing.B) {
	// 1000 ranges of 3 lengths
	var prefixes []netip.Prefix
	for i := range 1000 {
		bits := []int{32, 24, 16}[i%3]
		s := "10." + strconv.Itoa(i/256) + "." + strconv.Itoa(i%256) + ".0/" +
			strconv.Itoa(bits)
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}
	r := NewRanges(prefixes)
	addr := netip.MustParseAddr("192.0.2.1")

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			r.Contains(addr)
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
