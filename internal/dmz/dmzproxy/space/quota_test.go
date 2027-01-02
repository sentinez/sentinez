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

	"github.com/sentinez/common/szdef/normalize"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// placesSetting the setting, normalized, of the resource rsrc_<ns> of tenant,
// whose active waiting room admits places visitors.
func placesSetting(tenant, ns string, places int64) *edgepb.Setting {
	st := domainOf("rsrc_"+ns, ns, ns+".example.com")
	st.Metadata = &edgepb.Metadata{TenantId: tenant}
	st.Delivery = roomSetting(ns, activeRoom(places, "")).GetDelivery()
	normalize.NormalizeEdgeSetting(st)

	return st
}

// limitedRegistry a registry whose tenants take most of it each.
func limitedRegistry(most tenant.Size) *Registry {
	r := newSyncRegistry()
	r.tenants = tenant.NewTenants(tenant.Limits{Size: most})

	return r
}

// quotaTest the settings centraldata stores in order, then the resource it
// deletes, on an edge giving each tenant 100 places; want the places each
// namespace runs, 0 for one not served.
type quotaTest struct {
	name       string
	give       []*edgepb.Setting
	giveDelete string
	want       map[string]int64
}

func quotaTests() []quotaTest {
	a, b := placesSetting("tnt_1", "a", 60), placesSetting("tnt_1", "b", 60)
	off := placesSetting("tnt_1", "b", 60)
	off.Delivery.WaitingRooms[0].Status = typepb.Status_STATUS_DISABLE

	return []quotaTest{
		{"past it", []*edgepb.Setting{a, b}, "",
			map[string]int64{"a": 60, "b": 0}},
		{"of another tenant", []*edgepb.Setting{a,
			placesSetting("tnt_2", "b", 60)}, "",
			map[string]int64{"a": 60, "b": 60}},
		{"exactly it", []*edgepb.Setting{a, placesSetting("tnt_1", "b", 40)},
			"", map[string]int64{"a": 60, "b": 40}},
		{"a reload counts once", []*edgepb.Setting{a,
			placesSetting("tnt_1", "a", 80)}, "", map[string]int64{"a": 80}},
		{"a reload past it keeps what runs", []*edgepb.Setting{a,
			placesSetting("tnt_1", "a", 120)}, "",
			map[string]int64{"a": 60}},
		{"loaded once one is deleted", []*edgepb.Setting{a, b}, "rsrc_a",
			map[string]int64{"a": 0, "b": 60}},
		{"loaded once one is reduced", []*edgepb.Setting{a, b,
			placesSetting("tnt_1", "a", 30)}, "",
			map[string]int64{"a": 30, "b": 60}},
		{"the first that fits", []*edgepb.Setting{a, b,
			placesSetting("tnt_1", "c", 30), placesSetting("tnt_1", "d", 50)},
			"rsrc_a", map[string]int64{"b": 60, "c": 30, "d": 0}},
		{"moved to another tenant", []*edgepb.Setting{a, b,
			placesSetting("tnt_2", "a", 60)}, "",
			map[string]int64{"a": 60, "b": 60}},
		{"an inactive room takes none", []*edgepb.Setting{a, off}, "",
			map[string]int64{"a": 60}},
	}
}

func TestQuotaOfTheSettings(t *testing.T) {
	for _, tt := range quotaTests() {
		t.Run(tt.name, func(t *testing.T) {
			r := limitedRegistry(tenant.Size{RoomPlaces: 100})
			for _, s := range tt.give {
				id := s.GetIngress().GetResource().GetId()
				require.NoError(t, r.src.Central.Store(t.Context(), id, s))
			}
			require.NoError(t, r.src.Central.Delete(t.Context(),
				tt.giveDelete))

			for ns, want := range tt.want {
				assert.Equal(t, want, tenant.SizeOf(
					runs(r, ns).Setting).RoomPlaces, ns)
				assert.Equal(t, want > 0, loadedNs(r, ns), ns)
			}
		})
	}
}

// TestQuotaCountsWhatRuns the sum kept for a tenant is the one of what it
// runs, and goes with its last namespace.
func TestQuotaCountsWhatRuns(t *testing.T) {
	r := limitedRegistry(tenant.Size{RoomPlaces: 100, Limiters: 2})
	one, other := placesSetting("tnt_1", "a", 10), placesSetting("tnt_1",
		"b", 20)
	one.Security = securedSetting("a", "srule_1", "srlim_1", false).Security

	r.load("rsrc_a", one)
	r.load("rsrc_b", other)
	r.load("rsrc_a", one)
	require.Contains(t, r.tenants.Sizes(), "tnt_1")
	assert.Equal(t, tenant.Size{RoomPlaces: 30, Limiters: 1},
		r.tenants.Sizes()["tnt_1"])
	assert.Same(t, runs(r, "a").Tenant, runs(r, "b").Tenant)

	require.True(t, r.unload("rsrc_a", "a"))
	assert.Equal(t, tenant.Size{RoomPlaces: 20},
		r.tenants.Sizes()["tnt_1"])

	require.True(t, r.unload("rsrc_b", "b"))
	assert.Empty(t, r.tenants.Sizes())
}

// TestCheckOverTheQuota a setting szctl puts is refused before it is stored,
// unless it takes the place of one that leaves room for it.
func TestCheckOverTheQuota(t *testing.T) {
	r := limitedRegistry(tenant.Size{RoomPlaces: 100})
	stored := []*edgepb.ManagedSetting{{
		Setting: placesSetting("tnt_1", "a", 60), Revision: 1,
	}}
	r.src.ReplaceManaged(t.Context(), inStore(stored))
	require.True(t, loadedNs(r, "a"))

	err := r.Check(placesSetting("tnt_1", "b", 60), stored)
	require.ErrorIs(t, err, ErrQuota)
	assert.ErrorContains(t, err, "120 waiting room places, at most 100 "+
		"(SZ_TENANT_MAX_ROOM_PLACES)")

	assert.NoError(t, r.Check(placesSetting("tnt_1", "a", 90), stored))
	assert.NoError(t, r.Check(placesSetting("tnt_2", "b", 60), stored))
}

// TestCatalogOverTheQuota the setting waits for room, and says why.
func TestCatalogOverTheQuota(t *testing.T) {
	r := limitedRegistry(tenant.Size{RoomPlaces: 50})
	stored := []*edgepb.ManagedSetting{{
		Setting: placesSetting("tnt_1", "a", 60), Revision: 1,
	}}
	r.src.ReplaceManaged(t.Context(), inStore(stored))

	entries := r.Catalog(inStore(stored))
	require.Len(t, entries, 1)
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_WAITING,
		entries[0].State)
	assert.Contains(t, entries[0].Error, ErrQuota.Error())
}
