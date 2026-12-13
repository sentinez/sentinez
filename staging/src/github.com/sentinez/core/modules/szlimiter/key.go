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

package szlimiter

import "net/netip"

// IPv6PrefixBits is the prefix of the IPv6 addresses ClientKey keeps: a
// /64 is the smallest subnet given to a site, so a client holds all of it.
const IPv6PrefixBits = 64

// ClientKey returns the rate limit key of the client at ip: the address
// for IPv4 (an IPv4-mapped IPv6 address included), its /64 for IPv6. An
// ip that is not an address is returned as is. IPv4 is the fast path: ip
// itself is returned, without allocating.
func ClientKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Is4() {
		return ip
	}

	client := ClientAddr(addr)
	if client.Is4() {
		return client.String()
	}

	return netip.PrefixFrom(client, IPv6PrefixBits).String()
}

// ClientAddr the client of addr, as ClientKey keys it: addr for IPv4 (an
// IPv4-mapped IPv6 address included), the first address of its /64,
// without zone, for IPv6.
func ClientAddr(addr netip.Addr) netip.Addr {
	addr = addr.Unmap()
	if addr.Is4() {
		return addr
	}

	p, err := addr.WithZone("").Prefix(IPv6PrefixBits)
	if err != nil {
		return addr
	}

	return p.Addr()
}
