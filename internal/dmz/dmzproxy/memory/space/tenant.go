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
	"sync/atomic"
	"time"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
)

// _noTenant starts the key of a namespace without a tenant of its own, which
// no tenant id does.
const _noTenant = "ns:"

// _refusalLogEvery how often, at most, the requests refused to a tenant are
// logged.
const _refusalLogEvery = 10 * time.Second

// Tenant what the spaces of a tenant share of an edge, and how much of it
// they use. A nil Tenant has no limit.
type Tenant struct {
	key    string
	limits Limits

	// requests the ones being served
	requests atomic.Int64
	// refused the requests refused since loggedAt, in unix nanos
	refused  atomic.Int64
	loggedAt atomic.Int64
}

// NewTenant the tenant key (TenantKey), which uses nothing yet.
func NewTenant(key string, limits Limits) *Tenant {
	return &Tenant{key: key, limits: limits}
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
	if t == nil || t.limits.Requests == 0 {
		return true
	}

	// counted only once let in: the refused ones take no place, not even
	// for an instant
	for n := t.requests.Load(); n < t.limits.Requests; {
		if t.requests.CompareAndSwap(n, n+1) {
			return true
		}

		n = t.requests.Load()
	}

	t.refuse()

	return false
}

// Leave gives back the place Enter took.
func (t *Tenant) Leave() {
	if t != nil && t.limits.Requests != 0 {
		t.requests.Add(-1)
	}
}

// refuse counts a request refused, and logs the count at most once per
// _refusalLogEvery: a flood writes a line per interval, not one per request.
// The ingress event of each request tells its 503.
func (t *Tenant) refuse() {
	t.refused.Add(1)

	now, last := time.Now().UnixNano(), t.loggedAt.Load()
	if time.Duration(now-last) < _refusalLogEvery ||
		!t.loggedAt.CompareAndSwap(last, now) {
		return
	}

	szlog.Warnf("edge: refused %d requests of tenant %q: it has %d served "+
		"at once already", t.refused.Swap(0), t.key, t.limits.Requests)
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
