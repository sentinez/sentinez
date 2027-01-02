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

package tenant

import (
	"errors"
	"fmt"
	"math"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// ErrQuota a setting with which its tenant would take more of this edge than
// it may.
var ErrQuota = errors.New("over the quota of the tenant on this edge")

// Limits the most a tenant takes of an edge, all its namespaces together; 0:
// no limit.
type Limits struct {
	// Requests the ones served at once
	Requests int64
	// Conns the connections to its upstreams, the idle ones included
	Conns int64
	// Size of its settings
	Size Size
}

// Size what a setting holds of an edge for as long as it runs, and may grow
// to.
type Size struct {
	// RoomPlaces the visitors its waiting rooms admit at once: the edge
	// remembers each
	RoomPlaces int64
	// Limiters the rate limiters, each with its counters
	Limiters int64
}

// SizeOf the size of st: of its active rooms and limiters, the others are not
// built.
func SizeOf(st *edgepb.Setting) Size {
	var s Size

	for _, r := range st.GetDelivery().GetWaitingRooms() {
		if r.GetStatus() == typepb.Status_STATUS_ACTIVE {
			s.RoomPlaces = add(s.RoomPlaces, r.GetMaxConcurrent())
		}
	}

	for _, l := range st.GetSecurity().GetLimiters() {
		if l.GetStatus() == typepb.Status_STATUS_ACTIVE {
			s.Limiters++
		}
	}

	return s
}

// Add the size of a setting of size o beside s.
func (s Size) Add(o Size) Size {
	return Size{
		RoomPlaces: add(s.RoomPlaces, o.RoomPlaces),
		Limiters:   add(s.Limiters, o.Limiters),
	}
}

// Sub the size left of s without o, a part of it.
func (s Size) Sub(o Size) Size {
	return Size{
		RoomPlaces: s.RoomPlaces - o.RoomPlaces,
		Limiters:   s.Limiters - o.Limiters,
	}
}

// Check fails with ErrQuota, telling every limit it is over, when s is
// larger than most.
func (s Size) Check(most Size) error {
	return errors.Join(
		check("waiting room places", s.RoomPlaces, most.RoomPlaces,
			settingpb.Sz_SZ_TENANT_MAX_ROOM_PLACES),
		check("rate limiters", s.Limiters, most.Limiters,
			settingpb.Sz_SZ_TENANT_MAX_LIMITERS),
	)
}

// check fails when n of what is more than most, the value of key.
func check(what string, n, most int64, key settingpb.Sz) error {
	if most == 0 || n <= most {
		return nil
	}

	return fmt.Errorf("%w: %d %s, at most %d (%s)", ErrQuota, n, what, most,
		key)
}

// add a and b, which a setting chooses: a sum past an int64 is its largest,
// a negative b nothing.
func add(a, b int64) int64 {
	b = max(b, 0)
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}

	return a + b
}
