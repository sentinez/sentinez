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
	"cmp"
	"net/netip"
	"slices"
)

// prefixSet the IP ranges a namespace blocks, built once and never
// changed. Looking an address up costs one map lookup per distinct
// prefix length of its family.
type prefixSet struct {
	// lengths4, lengths6 the distinct lengths of the IPv4 and IPv6
	// ranges, longest first
	lengths4, lengths6 []int
	// masked the ranges, masked
	masked map[netip.Prefix]struct{}
}

// newPrefixSet the set of prefixes, nil when there is none.
func newPrefixSet(prefixes []netip.Prefix) *prefixSet {
	if len(prefixes) == 0 {
		return nil
	}

	s := &prefixSet{masked: make(map[netip.Prefix]struct{}, len(prefixes))}
	for _, p := range prefixes {
		p = p.Masked()
		s.masked[p] = struct{}{}

		lengths := &s.lengths6
		if p.Addr().Is4() {
			lengths = &s.lengths4
		}

		if !slices.Contains(*lengths, p.Bits()) {
			*lengths = append(*lengths, p.Bits())
		}
	}

	slices.SortFunc(s.lengths4, descending)
	slices.SortFunc(s.lengths6, descending)

	return s
}

// contains reports whether addr, unmapped and without zone, is in one of
// the ranges.
func (s *prefixSet) contains(addr netip.Addr) bool {
	lengths := s.lengths6
	if addr.Is4() {
		lengths = s.lengths4
	}

	for _, n := range lengths {
		p, err := addr.Prefix(n)
		if err != nil {
			continue
		}

		if _, ok := s.masked[p]; ok {
			return true
		}
	}

	return false
}

func descending(a, b int) int {
	return cmp.Compare(b, a)
}
