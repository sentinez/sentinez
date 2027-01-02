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
	"testing"

	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/central"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"

	sztable "github.com/sentinez/common/szstorage/table"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_victimNs     = "victim"
	_victimDomain = "shop.victim.example"
)

// tenantSetting the setting of tenant for the namespace of the victim, with
// a custom domain and a ruleset.
func tenantSetting(tenant string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: tenant},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: "rsrc_v", Namespace: _victimNs, Domain: _victimDomain,
		}},
		Security: &edgepb.Security{Ruleset: rulesetOf(1)},
	}
}

// tenantStored the store of szctl with the tenantSetting of tenant alone.
func tenantStored(tenant string) []*edgepb.ManagedSetting {
	return []*edgepb.ManagedSetting{
		{Setting: tenantSetting(tenant), Revision: 1}}
}

// contest the sources of settings for the namespace of the victim.
type contest struct {
	r    *Registry
	sink *central.Sink
}

func newContest() *contest {
	r := newSyncRegistry()

	return &contest{r: r, sink: sinkOf(r)}
}

// central gives the rows of the resource of tenant, none for "".
func (c *contest) central(t *testing.T, tenant string) {
	t.Helper()

	var rows []*centraldatapb.Change
	if tenant != "" {
		rows = append(rows, upsertOf(t, sztable.PlatformResources, "rsrc_a",
			&platformpb.Resource{
				Id: "rsrc_a", TenantId: tenant, Namespace: _victimNs,
			}))
	}
	require.NoError(t, c.sink.Replace(rows))
}

// do runs a step: the source, then the tenant of its setting.
func (c *contest) do(t *testing.T, step [2]string) {
	t.Helper()

	switch source, tenant := step[0], step[1]; source {
	case "central":
		c.central(t, tenant)
	case "file":
		c.r.share(t.Context(), tenantSetting(tenant))
	case "file gone":
		require.NoError(t, c.r.src.Synced.Delete(t.Context(), tenant))
	case "ctl":
		c.r.src.ReplaceManaged(t.Context(), inStore(tenantStored(tenant)))
	case "ctl gone":
		c.r.src.ReplaceManaged(t.Context(), inStore(nil))
	}
}

type tenantTest struct {
	name       string
	giveSteps  [][2]string
	wantOwner  string
	wantTenant string
}

func heldTests() []tenantTest {
	ctl := sources.CtlOwner("rsrc_v")

	return []tenantTest{
		{"szctl first", [][2]string{{"ctl", "tnt_v"}, {"central", "tnt_a"}},
			ctl, "tnt_v"},
		{"szctl last", [][2]string{{"central", "tnt_a"}, {"ctl", "tnt_v"}},
			ctl, "tnt_v"},
		{"file first", [][2]string{{"file", "tnt_v"}, {"central", "tnt_a"}},
			"tnt_v", "tnt_v"},
		{"file last", [][2]string{{"central", "tnt_a"}, {"file", "tnt_v"}},
			"tnt_v", "tnt_v"},
		{"file once szctl is gone", [][2]string{{"file", "tnt_v"},
			{"ctl", "tnt_a"}, {"central", "tnt_a"}, {"ctl gone", ""}},
			"tnt_v", "tnt_v"},
		{"resource moved to another tenant", [][2]string{{"ctl", "tnt_v"},
			{"central", "tnt_v"}, {"central", "tnt_a"}}, ctl, "tnt_v"},
	}
}

func takenTests() []tenantTest {
	return []tenantTest{
		{"same tenant", [][2]string{{"ctl", "tnt_v"}, {"central", "tnt_v"}},
			"rsrc_a", "tnt_v"},
		{"default tenant", [][2]string{{"file", defaults.TenantId},
			{"central", "tnt_a"}}, "rsrc_a", "tnt_a"},
		{"szctl of the default tenant", [][2]string{{"central", "tnt_a"},
			{"ctl", defaults.TenantId}}, "rsrc_a", "tnt_a"},
		{"once szctl is gone", [][2]string{{"ctl", "tnt_v"},
			{"central", "tnt_a"}, {"ctl gone", ""}}, "rsrc_a", "tnt_a"},
		{"over the default file once szctl is gone", [][2]string{
			{"file", defaults.TenantId}, {"ctl", "tnt_v"},
			{"central", "tnt_a"}, {"ctl gone", ""}}, "rsrc_a", "tnt_a"},
		{"once the file is gone", [][2]string{{"central", "tnt_a"},
			{"file", "tnt_v"}, {"file gone", "tnt_v"}}, "rsrc_a", "tnt_a"},
		{"once szctl has its tenant", [][2]string{{"file", "tnt_v"},
			{"central", "tnt_a"}, {"ctl", "tnt_a"}}, "rsrc_a", "tnt_a"},
	}
}

// TestNamespaceOfAnotherTenant a resource of the console takes the
// namespace of a setting of szctl or the file only within its tenant,
// whatever the order they come in (#717).
func TestNamespaceOfAnotherTenant(t *testing.T) {
	for _, tt := range append(heldTests(), takenTests()...) {
		t.Run(tt.name, func(t *testing.T) {
			c := newContest()
			for _, step := range tt.giveSteps {
				c.do(t, step)
			}

			assert.Equal(t, tt.wantOwner, heldBy(c.r.owners, _victimNs))
			st, err := c.r.Setting(_victimNs)
			require.NoError(t, err)
			assert.Equal(t, tt.wantTenant, st.GetMetadata().GetTenantId())
		})
	}
}

// TestVictimStaysServed the custom domain and the ruleset of the victim stay
// its own, and the resource of the other tenant is shown waiting.
func TestVictimStaysServed(t *testing.T) {
	c := newContest()
	c.do(t, [2]string{"ctl", "tnt_v"})
	c.do(t, [2]string{"central", "tnt_a"})

	assert.Equal(t, _victimNs, heldBy(c.r.hosts, _victimDomain))
	assert.Equal(t, uint32(1), rulesetLevel(t, c.r, _victimNs))

	written, ok := c.r.src.Central.Load("rsrc_a")
	require.True(t, ok)
	assert.Nil(t, written.GetSecurity().GetRuleset(),
		"the ruleset of the victim is no base of another tenant")

	stored := tenantStored("tnt_v")
	assert.Equal(t, map[edgepb.SettingSource]edgepb.SettingState{
		sources.Ctl:     edgepb.SettingState_SETTING_STATE_LOADED,
		sources.Central: edgepb.SettingState_SETTING_STATE_WAITING,
	}, statesOf(c.r.Catalog(inStore(stored))))
}

// TestCheckUnderAWaitingResource the resource that waits for the namespace
// does not keep szctl from changing the setting that holds it.
func TestCheckUnderAWaitingResource(t *testing.T) {
	c := newContest()
	c.do(t, [2]string{"ctl", "tnt_v"})
	c.do(t, [2]string{"central", "tnt_a"})
	stored := tenantStored("tnt_v")

	next := tenantSetting("tnt_v")
	next.Ingress.Resource.Name = "changed"
	require.NoError(t, c.r.Check(next, stored))

	next.Ingress.Resource.Id = "rsrc_a"
	require.ErrorIs(t, c.r.Check(next, stored), ErrCentral,
		"the id is of the resource of the console")
}
