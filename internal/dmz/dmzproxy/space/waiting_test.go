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
	"context"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// the custom domains the resources of waitingTests exchange.
const (
	_domainX = "x.example.com"
	_domainY = "y.example.com"
)

// domainOf the setting of resource id at namespace ns and custom domain.
func domainOf(id, ns, domain string) *edgepb.Setting {
	return nsSetting(id, ns, domain, edgepb.TlsMode_TLS_MODE_TERMINATE)
}

// settingA the setting of rsrc_1, at namespace wt-a, with domain.
func settingA(domain string) *edgepb.Setting {
	return domainOf("rsrc_1", "wt-a", domain)
}

// settingB the setting of rsrc_2, at namespace wt-b, with domain.
func settingB(domain string) *edgepb.Setting {
	return domainOf("rsrc_2", "wt-b", domain)
}

// waitingTest a sequence of settings centraldata stores, by resource id,
// and the namespace each host resolves to at the end ("" for none).
type waitingTest struct {
	name string
	give []*edgepb.Setting
	// giveDelete a resource deleted last, or none
	giveDelete string
	want       map[string]string
}

func waitingTests() []waitingTest {
	return []waitingTest{
		{
			name: "domain moved, new holder first",
			give: []*edgepb.Setting{settingA(_domainX),
				settingB(_domainX), settingA(_domainY)},
			want: map[string]string{_domainX: "wt-b", _domainY: "wt-a"},
		},
		{
			name: "domains exchanged",
			give: []*edgepb.Setting{settingA(_domainX),
				settingB(_domainY), settingA(_domainY),
				settingB(_domainX)},
			want: map[string]string{_domainX: "wt-b", _domainY: "wt-a"},
		},
		{
			name: "holder deleted",
			give: []*edgepb.Setting{settingA(_domainX),
				settingB(_domainX)},
			giveDelete: "rsrc_1",
			want:       map[string]string{_domainX: "wt-b"},
		},
		{
			name: "no longer wanted",
			give: []*edgepb.Setting{settingA(_domainX),
				settingB(_domainX), settingB(_domainY)},
			giveDelete: "rsrc_1",
			want:       map[string]string{_domainX: "", _domainY: "wt-b"},
		},
		{
			name: "still held",
			give: []*edgepb.Setting{settingA(_domainX),
				settingB(_domainX)},
			want: map[string]string{_domainX: "wt-a"},
		},
	}
}

func TestLoadsARefusedDomainOnceReleased(t *testing.T) {
	for _, tt := range waitingTests() {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			r := newSyncRegistry()
			t.Cleanup(func() {
				for _, id := range []string{"rsrc_1", "rsrc_2"} {
					_ = r.src.Central.Delete(ctx, id)
				}
			})

			for _, s := range tt.give {
				id := s.GetIngress().GetResource().GetId()
				require.NoError(t, r.src.Central.Store(ctx, id, s))
			}
			require.NoError(t, r.src.Central.Delete(ctx, tt.giveDelete))

			for domain, want := range tt.want {
				ns, _ := r.Namespace(domain)
				assert.Equal(t, want, ns, domain)
				if want != "" {
					assert.Equal(t, domain,
						runs(r, ns).Resource().GetDomain())
				}
			}
		})
	}
}

// TestLoadsARefusedNamespaceOnceReleased checks the settings of the edges,
// which do not take a namespace from its holder.
func TestLoadsARefusedNamespaceOnceReleased(t *testing.T) {
	ctx := context.Background()
	r := newSyncRegistry()
	r.share(ctx, newSetting("tnt_1", "wt-ns"))
	r.share(ctx, newSetting("tnt_2", "wt-ns"))
	require.Equal(t, "tnt_1", heldBy(r.owners, "wt-ns"))
	t.Cleanup(func() { r.unload("tnt_2", "wt-ns") })

	require.NoError(t, r.src.Synced.Delete(ctx, "tnt_1"))

	assert.True(t, loadedNs(r, "wt-ns"))
	assert.Equal(t, "tnt_2", heldBy(r.owners, "wt-ns"))
}
