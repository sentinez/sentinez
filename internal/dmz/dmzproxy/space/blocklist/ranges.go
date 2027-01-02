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

// Ranges the IP ranges the secrules of a namespace block, never changed
// once built. Looking an address up costs one map lookup per distinct
// prefix length of its family. A nil Ranges has none.
type Ranges struct {
	// lengths4, lengths6 the distinct lengths of the IPv4 and IPv6
	// ranges, longest first
	lengths4, lengths6 []int
	// masked the ranges, masked
	masked map[netip.Prefix]struct{}
}

// NewRanges the ranges of prefixes, nil when there is none.
func NewRanges(prefixes []netip.Prefix) *Ranges {
	if len(prefixes) == 0 {
		return nil
	}

	r := &Ranges{masked: make(map[netip.Prefix]struct{}, len(prefixes))}
	for _, p := range prefixes {
		p = p.Masked()
		r.masked[p] = struct{}{}

		lengths := &r.lengths6
		if p.Addr().Is4() {
			lengths = &r.lengths4
		}

		if !slices.Contains(*lengths, p.Bits()) {
			*lengths = append(*lengths, p.Bits())
		}
	}

	slices.SortFunc(r.lengths4, descending)
	slices.SortFunc(r.lengths6, descending)

	return r
}

// Contains reports whether addr is in one of the ranges.
func (r *Ranges) Contains(addr netip.Addr) bool {
	if r == nil || !addr.IsValid() {
		return false
	}

	addr = addr.Unmap().WithZone("")

	lengths := r.lengths6
	if addr.Is4() {
		lengths = r.lengths4
	}

	for _, n := range lengths {
		p, err := addr.Prefix(n)
		if err != nil {
			continue
		}

		if _, ok := r.masked[p]; ok {
			return true
		}
	}

	return false
}

func descending(a, b int) int {
	return cmp.Compare(b, a)
}
