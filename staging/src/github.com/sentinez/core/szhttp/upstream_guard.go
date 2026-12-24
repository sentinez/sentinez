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

package szhttp

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"syscall"
)

// ErrUpstreamAddr an upstream resolved to an address the edge does not
// dial.
var ErrUpstreamAddr = errors.New("upstream address refused")

// UpstreamPrivate the name ParseUpstreamGuard takes for the addresses of
// the host and of private networks.
const UpstreamPrivate = "private"

var (
	// _neverUpstream the addresses no upstream has: this host, the link
	// (the metadata service of the clouds, 169.254.169.254), multicast and
	// broadcast, and the metadata services over IPv6 of AWS and Google.
	_neverUpstream = prefixesOf("0.0.0.0/8", "169.254.0.0/16",
		"224.0.0.0/4", "255.255.255.255/32", "::/128", "fe80::/10",
		"ff00::/8", "fd00:ec2::254/128", "fd20:ce::254/128")

	// _privateUpstream the addresses of UpstreamPrivate: loopback, private
	// networks and the shared space of the carriers.
	_privateUpstream = prefixesOf("127.0.0.0/8", "10.0.0.0/8",
		"172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "::1/128",
		"fc00::/7")
)

// UpstreamGuard the addresses the edge refuses to dial an upstream at. It
// is checked on the address a connection goes to, once resolved: a name
// that resolves to another address later (DNS rebinding) gains nothing.
// The zero value refuses the addresses no upstream has; private ones are
// allowed, the origins of a self-hosted edge often being there.
type UpstreamGuard struct {
	refused []netip.Prefix
}

// ParseUpstreamGuard the guard refusing also s, a comma-separated list of
// CIDRs, IP addresses and UpstreamPrivate, eg "private,198.51.100.0/24".
func ParseUpstreamGuard(s string) (UpstreamGuard, error) {
	var refused []netip.Prefix
	for v := range strings.SplitSeq(s, ",") {
		v = strings.TrimSpace(v)
		switch v {
		case "":
			continue
		case UpstreamPrivate:
			refused = append(refused, _privateUpstream...)
			continue
		}

		p, err := ParsePrefix(v)
		if err != nil {
			return UpstreamGuard{}, fmt.Errorf("upstream address %q: %w",
				v, err)
		}

		refused = append(refused, p)
	}

	return UpstreamGuard{refused: refused}, nil
}

// Check returns ErrUpstreamAddr when no upstream may be dialed at addr.
func (g UpstreamGuard) Check(addr netip.Addr) error {
	// a prefix contains no address with a zone
	addr = addr.Unmap().WithZone("")
	in := func(p netip.Prefix) bool { return p.Contains(addr) }
	if !addr.IsValid() || slices.ContainsFunc(_neverUpstream, in) ||
		slices.ContainsFunc(g.refused, in) {
		return fmt.Errorf("%w: %s", ErrUpstreamAddr, addr)
	}

	return nil
}

// CheckAddr is Check of addr, the peer of a connection.
func (g UpstreamGuard) CheckAddr(addr net.Addr) error {
	if addr == nil {
		return g.Check(netip.Addr{})
	}

	return g.Control(addr.Network(), addr.String(), nil)
}

// Control is a net.Dialer.Control: it refuses address, "ip:port", before
// the connection is made.
func (g UpstreamGuard) Control(_, address string, _ syscall.RawConn) error {
	addr, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUpstreamAddr, err)
	}

	return g.Check(addr.Addr())
}

func prefixesOf(cidrs ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(cidrs))
	for _, cidr := range cidrs {
		prefixes = append(prefixes, netip.MustParsePrefix(cidr))
	}

	return prefixes
}
