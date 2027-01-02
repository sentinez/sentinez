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

import (
	"net/netip"
	"testing"

	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/tenant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpstreamMaxConns(t *testing.T) {
	tests := []struct {
		name      string
		giveValue string
		wantConns int
	}{
		{"unset", "", defaults.UpstreamMaxConns},
		{"set", "32", 32},
		{"highest", "65535", 65535},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upstreamMaxConns(maxConnsConfig(tt.giveValue))

			require.NoError(t, err)
			assert.Equal(t, tt.wantConns, got)
		})
	}
}

func TestUpstreamMaxConnsRejectsInvalid(t *testing.T) {
	tests := []struct {
		name      string
		giveValue string
	}{
		{"not a number", "many"},
		{"zero", "0"},
		{"negative", "-1"},
		{"above the highest", "65536"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := upstreamMaxConns(maxConnsConfig(tt.giveValue))

			assert.ErrorContains(t, err, "SZ_UPSTREAM_MAX_CONNS")
		})
	}
}

func denyConfig(value string) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_UPSTREAM_DENY.String(): value,
	}}
}

func TestUpstreamGuardRejectsInvalid(t *testing.T) {
	_, err := upstreamGuard(denyConfig("everything"))

	assert.ErrorContains(t, err, "SZ_UPSTREAM_DENY")
}

func TestNewBuilder(t *testing.T) {
	b, err := newBuilder(denyConfig("10.0.0.0/8"))

	require.NoError(t, err)
	assert.Equal(t, defaults.UpstreamMaxConns, b.Upstream.MaxConns)
	assert.ErrorIs(t, b.Upstream.Guard.Check(
		netip.MustParseAddr("10.0.0.1")), szhttp.ErrUpstreamAddr)
	assert.Nil(t, b.Sealer, "without SZ_DATA_KEY")
}

// maxConnsConfig the config of the edge whose SZ_UPSTREAM_MAX_CONNS is
// value, unset when empty.
func maxConnsConfig(value string) *settingpb.Config {
	if value == "" {
		return &settingpb.Config{}
	}

	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_UPSTREAM_MAX_CONNS.String(): value,
	}}
}

// tenantConfig the config of an edge with the limits of a tenant, each unset
// when empty.
func tenantConfig(requests, conns, places, limiters string,
) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_TENANT_MAX_REQUESTS.String():       requests,
		settingpb.Sz_SZ_TENANT_MAX_UPSTREAM_CONNS.String(): conns,
		settingpb.Sz_SZ_TENANT_MAX_ROOM_PLACES.String():    places,
		settingpb.Sz_SZ_TENANT_MAX_LIMITERS.String():       limiters,
	}}
}

func TestTenantLimits(t *testing.T) {
	got, err := tenantLimits(tenantConfig("", "", "", ""))
	require.NoError(t, err)
	assert.Equal(t, tenant.Limits{Size: tenant.Size{
		RoomPlaces: defaults.TenantMaxRoomPlaces,
		Limiters:   defaults.TenantMaxLimiters,
	}}, got, "unset")

	got, err = tenantLimits(tenantConfig("7", "6", "8", "9"))
	require.NoError(t, err)
	assert.Equal(t, tenant.Limits{Requests: 7, Conns: 6,
		Size: tenant.Size{RoomPlaces: 8, Limiters: 9}}, got)
}

func TestTenantLimitsRejectsInvalid(t *testing.T) {
	tests := []struct {
		name string
		give *settingpb.Config
		want string
	}{
		{"zero requests", tenantConfig("0", "", "", ""),
			"SZ_TENANT_MAX_REQUESTS"},
		{"connections past an int32",
			tenantConfig("", "2147483648", "", ""),
			"SZ_TENANT_MAX_UPSTREAM_CONNS"},
		{"places not a number", tenantConfig("", "", "1e6", ""),
			"SZ_TENANT_MAX_ROOM_PLACES"},
		{"negative limiters", tenantConfig("", "", "", "-1"),
			"SZ_TENANT_MAX_LIMITERS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tenantLimits(tt.give)
			assert.ErrorContains(t, err, tt.want)
		})
	}
}
