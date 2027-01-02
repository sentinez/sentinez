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

package directory

import (
	"maps"
	"slices"
	"sync"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// Waiting the settings refused because another resource holds their
// namespace or custom domain, or because their tenant has no room for them:
// nothing sends them again once it is released, the synced maps skipping a
// value they hold.
type Waiting struct {
	mu   sync.Mutex
	byId map[string]*edgepb.Setting
}

// NewWaiting none waits yet.
func NewWaiting() *Waiting {
	return &Waiting{byId: make(map[string]*edgepb.Setting)}
}

// Add keeps s, the setting of resource id, in place of the one id has.
func (w *Waiting) Add(id string, s *edgepb.Setting) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.byId[id] = s
}

// Drop forgets the setting of resource id.
func (w *Waiting) Drop(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.byId, id)
}

// Of the setting resource id waits for, nil for none.
func (w *Waiting) Of(id string) *edgepb.Setting {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.byId[id]
}

// Take removes and returns the first setting, by resource id, that free
// accepts.
func (w *Waiting) Take(free func(id string, s *edgepb.Setting) bool,
) (string, *edgepb.Setting, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	for _, id := range slices.Sorted(maps.Keys(w.byId)) {
		if s := w.byId[id]; free(id, s) {
			delete(w.byId, id)
			return id, s, true
		}
	}

	return "", nil, false
}
