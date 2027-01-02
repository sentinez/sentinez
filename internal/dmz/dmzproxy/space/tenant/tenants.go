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
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// Tenants the ones with a namespace on this edge, by key, and what their
// settings take of it together. The requests do not read it: its owner takes
// a lock around it.
type Tenants struct {
	limits Limits
	byKey  map[string]*account
}

// account what a tenant runs on this edge.
type account struct {
	tenant   *Tenant
	settings int
	size     Size
}

// NewTenants none yet, each to be bounded by limits.
func NewTenants(limits Limits) *Tenants {
	return &Tenants{limits: limits, byKey: make(map[string]*account)}
}

// Admit returns the tenant of st, a setting to run in place of running, nil
// for none. It fails with ErrQuota when the settings of the tenant would take
// more than they may with st. It changes nothing.
func (t *Tenants) Admit(running, st *edgepb.Setting) (*Tenant, error) {
	key, size := Key(st), SizeOf(st)

	u, ok := t.byKey[key]
	if !ok {
		return New(key, t.limits), size.Check(t.limits.Size)
	}

	held := u.size
	if running != nil && Key(running) == key {
		held = held.Sub(SizeOf(running))
	}

	return u.tenant, held.Add(size).Check(t.limits.Size)
}

// Enter counts st, which a namespace of owner runs from now on.
func (t *Tenants) Enter(owner *Tenant, st *edgepb.Setting) {
	u, ok := t.byKey[owner.Key()]
	if !ok {
		u = &account{tenant: owner}
		t.byKey[owner.Key()] = u
	}

	u.settings++
	u.size = u.size.Add(SizeOf(st))
}

// Leave counts st, which its namespace runs no more, out of owner, and
// reports whether it was the last one of it.
func (t *Tenants) Leave(owner *Tenant, st *edgepb.Setting) bool {
	u, ok := t.byKey[owner.Key()]
	if !ok {
		return false
	}

	u.settings--
	u.size = u.size.Sub(SizeOf(st))
	if u.settings > 0 {
		return false
	}

	delete(t.byKey, owner.Key())

	return true
}

// Sizes what the settings of each tenant take together, by key.
func (t *Tenants) Sizes() map[string]Size {
	sizes := make(map[string]Size, len(t.byKey))
	for key, u := range t.byKey {
		sizes[key] = u.size
	}

	return sizes
}
