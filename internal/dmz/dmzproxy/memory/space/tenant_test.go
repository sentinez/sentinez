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

package space

import (
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/stretchr/testify/assert"
)

func scopedSetting(tenant, resource, ns string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: tenant},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: resource, Namespace: ns,
		}},
	}
}

func TestTenantKey(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"its tenant", "tnt_1", "tnt_1"},
		{"none", "", "ns:shop"},
		{"local use", defaults.TenantId, "ns:shop"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TenantKey(scopedSetting(tt.give, "rsrc_1", "shop"))
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestCacheScopeTellsSettingsApart settings whose ids, back to back, would
// read the same have scopes of their own.
func TestCacheScopeTellsSettingsApart(t *testing.T) {
	scope := func(tenant, resource, ns string) string {
		return string(cacheScope(scopedSetting(tenant, resource, ns)))
	}

	base := scope("t1", "r1", "shop")
	assert.Equal(t, base, scope("t1", "r1", "shop"))

	for _, other := range []string{
		scope("t2", "r1", "shop"),
		scope("t1", "r2", "shop"),
		scope("t1", "r1", "shops"),
		scope("t1r", "1", "shop"),
		scope("t", "1r1", "shop"),
	} {
		assert.NotEqual(t, base, other)
	}
}
