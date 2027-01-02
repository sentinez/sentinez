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

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
)

// _noTenant starts the key of a namespace without a tenant of its own, which
// no tenant id does.
const _noTenant = "ns:"

// OwnTenant reports whether id is a tenant of its own: neither none nor the
// one of a setting for local use.
func OwnTenant(id string) bool {
	return id != "" && id != defaults.TenantId
}

func tenantOf(st *edgepb.Setting) string {
	return st.GetMetadata().GetTenantId()
}

// tenantKey the tenant of st, or its namespace alone without one of its own:
// two such settings have nothing in common.
func tenantKey(st *edgepb.Setting) string {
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
