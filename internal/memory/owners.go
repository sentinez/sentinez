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

package memory

import "sync"

// owners the resource id holding each namespace.
type owners struct {
	mu   sync.Mutex
	byNs map[string]string
}

func newOwners() *owners {
	return &owners{byNs: make(map[string]string)}
}

// claim gives namespace ns to resource id, unless another one holds it:
// it returns the holder.
func (o *owners) claim(ns, id string) (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if owner, ok := o.byNs[ns]; ok && owner != id {
		return owner, false
	}

	o.byNs[ns] = id

	return id, true
}

// take gives namespace ns to resource id, whoever held it.
func (o *owners) take(ns, id string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.byNs[ns] = id
}

// release frees namespace ns if resource id holds it, and reports whether
// it did.
func (o *owners) release(ns, id string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.byNs[ns] != id {
		return false
	}

	delete(o.byNs, ns)

	return true
}
