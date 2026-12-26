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
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
)

var errMappedPrefix = errors.New("IPv4-mapped prefix shorter than /96")

// TrustedProxies the proxies whose X-Forwarded-For and X-Real-IP headers
// name the client. The zero value trusts none: the client is the peer of
// the connection.
type TrustedProxies struct {
	prefixes []netip.Prefix
}

// ParseTrustedProxies parses a comma-separated list of CIDRs or bare IP
// addresses, eg "10.0.0.0/8, 192.168.1.10". An empty s trusts none.
func ParseTrustedProxies(s string) (TrustedProxies, error) {
	prefixes, err := ParsePrefixes(s)
	if err != nil {
		return TrustedProxies{}, fmt.Errorf("trusted proxy %w", err)
	}

	return TrustedProxies{prefixes: prefixes}, nil
}

// Trusts reports whether addr, an IP address without port, is a trusted
// proxy.
func (t TrustedProxies) Trusts(addr []byte) bool {
	if len(t.prefixes) == 0 {
		return false
	}

	ip, ok := parseIP(addr)

	return ok && t.contains(ip)
}

// TrustsAddr reports whether ip, the peer of a connection, is a trusted
// proxy. It parses nothing, for the TLS handshake.
func (t TrustedProxies) TrustsAddr(ip netip.Addr) bool {
	return len(t.prefixes) != 0 && t.contains(ip.Unmap())
}

// ClientIP returns the IP address of the client of a request whose peer
// is remote (host:port), carrying the X-Forwarded-For lines xff, in the
// order they came, and the X-Real-IP realIP.
//
// The headers are read only when remote is a trusted proxy: the client is
// then the right-most hop of X-Forwarded-For that is not, the hops left of
// it being what the client chose. A hop that is no IP address stops the
// walk at the last trusted one. Without X-Forwarded-For, X-Real-IP names
// the client.
func (t TrustedProxies) ClientIP(
	remote []byte, xff [][]byte, realIP []byte) []byte {
	peer := StripPort(remote)
	if !t.Trusts(peer) {
		return peer
	}

	if ip, ok := t.forwardedFor(peer, xff); ok {
		return ip
	}

	if ip := StripPort(bytes.TrimSpace(realIP)); len(ip) > 0 {
		if _, ok := parseIP(ip); ok {
			return ip
		}
	}

	return peer
}

// forwardedFor walks the hops of xff from the right, past peer, the
// trusted proxy the request came from. It reports false when xff has no
// hop.
func (t TrustedProxies) forwardedFor(
	peer []byte, xff [][]byte) ([]byte, bool) {
	last, hops := peer, false
	for _, line := range slices.Backward(xff) {
		for line = bytes.TrimSpace(line); len(line) > 0; {
			var hop []byte
			if hop, line = lastHop(line); len(hop) == 0 {
				continue
			}

			ip, ok := parseIP(hop)
			if !ok {
				return last, true
			}

			if !t.contains(ip) {
				return hop, true
			}

			last, hops = hop, true
		}
	}

	return last, hops
}

// contains reports whether ip is in one of the prefixes.
func (t TrustedProxies) contains(ip netip.Addr) bool {
	for _, p := range t.prefixes {
		if p.Contains(ip) {
			return true
		}
	}

	return false
}

// lastHop splits the right-most hop, without its port, off line.
func lastHop(line []byte) (hop, rest []byte) {
	i := bytes.LastIndexByte(line, ',')
	hop = StripPort(bytes.TrimSpace(line[i+1:]))
	if i < 0 {
		return hop, nil
	}

	return hop, bytes.TrimSpace(line[:i])
}

// parseIP parses addr, IPv4-mapped IPv6 addresses as IPv4.
func parseIP(addr []byte) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(bytesconv.B2s(addr))
	if err != nil {
		return netip.Addr{}, false
	}

	return ip.Unmap(), true
}

// ParsePrefixes parses a comma-separated list of what ParsePrefix does, its
// empty elements skipped.
func ParsePrefixes(s string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for v := range strings.SplitSeq(s, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}

		p, err := ParsePrefix(v)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", v, err)
		}

		prefixes = append(prefixes, p)
	}

	return prefixes, nil
}

// ParsePrefix parses a CIDR, or an IP address as the prefix of itself:
// masked, an IPv4-mapped one as IPv4 (an error when shorter than /96),
// without zone.
func ParsePrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, err
		}

		if p.Addr().Is4In6() {
			if p.Bits() < 96 {
				return netip.Prefix{}, errMappedPrefix
			}

			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}

		return p.Masked(), nil
	}

	ip, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}

	ip = ip.Unmap()

	return netip.PrefixFrom(ip, ip.BitLen()), nil
}
