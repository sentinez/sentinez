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

package space

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
)

// _noTenant starts the key of a namespace without a tenant of its own, which
// no tenant id does.
const _noTenant = "ns:"

// Tenant what the spaces of a tenant share of an edge, and how much of it
// they use. A nil Tenant has no limit.
type Tenant struct {
	key string

	// requests the ones being served
	requests gate
	// conns the connections to the upstreams
	conns gate

	// mu guards spaces, reclaiming is held while room is made in conns: a
	// connection that waits for it finds what is left of the one before
	mu         sync.Mutex
	spaces     map[*Space]struct{}
	reclaiming sync.Mutex
}

// NewTenant the tenant key (TenantKey), which uses nothing yet.
func NewTenant(key string, limits Limits) *Tenant {
	t := &Tenant{key: key, spaces: make(map[*Space]struct{})}
	t.requests.most, t.conns.most = limits.Requests, limits.Conns

	return t
}

// Key of t (TenantKey), "" for nil.
func (t *Tenant) Key() string {
	if t == nil {
		return ""
	}

	return t.key
}

// Enter takes a place for a request, which Leave gives back once it is
// served. It reports false when the tenant has none left: the request is
// refused, and has nothing to give back.
func (t *Tenant) Enter() bool {
	if t == nil || t.requests.enter() {
		return true
	}

	// the ingress event of each request tells its 503
	if n := t.requests.refuse(); n > 0 {
		szlog.Warnf("edge: refused %d requests of tenant %q: it has %d "+
			"served at once already", n, t.key, t.requests.most)
	}

	return false
}

// Leave gives back the place Enter took.
func (t *Tenant) Leave() {
	if t != nil {
		t.requests.leave()
	}
}

var _ szhttp.ConnQuota = (*Tenant)(nil)

// Conns the quota of the connections to the upstreams of t, nil when they
// have no limit.
func (t *Tenant) Conns() szhttp.ConnQuota {
	if t == nil || t.conns.most == 0 {
		return nil
	}

	return t
}

// Acquire implements szhttp.ConnQuota. A tenant with no place left gets the
// one of a connection no request uses, if any: the idle ones are kept for
// speed only.
func (t *Tenant) Acquire() (func(), error) {
	if t.conns.enter() || t.reclaim() {
		return t.conns.leave, nil
	}

	if n := t.conns.refuse(); n > 0 {
		szlog.Warnf("edge: refused %d connections to the upstreams of "+
			"tenant %q: it has %d in use already", n, t.key, t.conns.most)
	}

	return nil, fmt.Errorf("tenant %q: %w", t.key, szhttp.ErrConnQuota)
}

// reclaim closes the idle connections of the spaces of t, an upstream after
// another, until the caller has the place of one; false when none is idle.
func (t *Tenant) reclaim() bool {
	t.reclaiming.Lock()
	defer t.reclaiming.Unlock()

	// the one before closed the connections of a whole upstream
	if t.conns.enter() {
		return true
	}

	t.mu.Lock()
	running := slices.Collect(maps.Keys(t.spaces))
	t.mu.Unlock()

	return slices.ContainsFunc(running, func(s *Space) bool {
		return s.Upstreams.Reclaim(t.conns.enter)
	})
}

// run adds s to the spaces of t.
func (t *Tenant) run(s *Space) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.spaces[s] = struct{}{}
}

// stop takes s out of the spaces of t.
func (t *Tenant) stop(s *Space) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.spaces, s)
}

// OwnTenant reports whether id is a tenant of its own: neither none nor the
// one of a setting for local use.
func OwnTenant(id string) bool {
	return id != "" && id != defaults.TenantId
}

func tenantOf(st *edgepb.Setting) string {
	return st.GetMetadata().GetTenantId()
}

// TenantKey who the edge counts what st uses on: the tenant of st, or its
// namespace alone without one of its own: two such settings have nothing in
// common.
func TenantKey(st *edgepb.Setting) string {
	if id := tenantOf(st); OwnTenant(id) {
		return id
	}

	return _noTenant + st.GetIngress().GetResource().GetNamespace()
}

// cacheScope the tenant, the resource and the namespace of st, each after
// its length: no two scopes are the same, nor the start of another. The
// tenant and the resource tell apart two owners of a namespace, one after the
// other.
func cacheScope(st *edgepb.Setting) []byte {
	res := st.GetIngress().GetResource()

	var scope []byte
	for _, part := range []string{
		tenantOf(st), res.GetId(), res.GetNamespace(),
	} {
		scope = binary.AppendUvarint(scope, uint64(len(part)))
		scope = append(scope, part...)
	}

	return scope
}
