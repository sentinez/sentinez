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

package directory

import (
	"maps"
	"slices"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// Unserved the settings the edge does not serve, by the resource id of each:
// the ones that fail, and the ones that wait for what another one has, a
// namespace, a custom domain or the room of their tenant. Nothing sends those
// again once it is free, the synced maps skipping a value they hold.
type Unserved struct {
	byId map[string]unserved
}

// unserved a setting not served.
type unserved struct {
	// reason "" for one that waits as it should, a higher source having
	// its namespace
	reason string
	// waits the setting to serve once it can be, nil for one that fails
	waits *edgepb.Setting
}

// NewUnserved every setting is served yet.
func NewUnserved() *Unserved {
	return &Unserved{byId: make(map[string]unserved)}
}

// Fail keeps reason, why the setting of resource id cannot be served.
func (u *Unserved) Fail(id, reason string) {
	u.byId[id] = unserved{reason: reason}
}

// Wait keeps st, the setting of resource id, which reason keeps from being
// served for now, for Take.
func (u *Unserved) Wait(id, reason string, st *edgepb.Setting) {
	u.byId[id] = unserved{reason: reason, waits: st}
}

// Forget what became of the setting of resource id.
func (u *Unserved) Forget(id string) {
	delete(u.byId, id)
}

// Reason why the setting of resource id is not served, "" for none.
func (u *Unserved) Reason(id string) string {
	return u.byId[id].reason
}

// Waiting the setting of resource id that waits, nil for none.
func (u *Unserved) Waiting(id string) *edgepb.Setting {
	return u.byId[id].waits
}

// Take removes and returns the first waiting setting, by resource id, that
// free accepts.
func (u *Unserved) Take(free func(id string, st *edgepb.Setting) bool,
) (string, *edgepb.Setting, bool) {
	for _, id := range slices.Sorted(maps.Keys(u.byId)) {
		if st := u.byId[id].waits; st != nil && free(id, st) {
			delete(u.byId, id)
			return id, st, true
		}
	}

	return "", nil, false
}
