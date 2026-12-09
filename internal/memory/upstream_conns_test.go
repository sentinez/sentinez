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
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _plainTarget the target of the upstream of maxConnsSetting.
const _plainTarget = "http://" + _upstreamServer

// maxConnsSetting the setting of ns proxying to _upstreamServer over
// http, which bounds its connections to n.
func maxConnsSetting(ns string, n uint32) *edgepb.Setting {
	st := proxySetting(ns, _upstreamServer)
	st.Ingress.Resource.Locations[0].ProxyPass[0].MaxConns = n

	return st
}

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

func TestLoadReverseProxyMaxConns(t *testing.T) {
	tests := []struct {
		name      string
		giveConns uint32
		wantConns int
	}{
		{"edge-wide", 0, _testMaxConns},
		{"of the upstream", 8, 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, srv := closeStore(t, _upstreamNs)

			err := m.loadReverseProxy(maxConnsSetting(_upstreamNs,
				tt.giveConns))

			require.NoError(t, err)
			assert.Equal(t, tt.wantConns, srv.maxConns[_plainTarget])
		})
	}
}

func TestLoadReverseProxySharesByBound(t *testing.T) {
	m, srv := closeStore(t, "a.example", "b.example", "c.example")

	require.NoError(t, m.loadReverseProxy(maxConnsSetting("a.example", 8)))
	require.NoError(t, m.loadReverseProxy(maxConnsSetting("b.example", 8)))
	shared := srv.proxies[_plainTarget]
	require.NoError(t, m.loadReverseProxy(maxConnsSetting("c.example", 0)))

	assert.Equal(t, 2, m.proxy.pool.shared[sharedKey{
		target: _plainTarget, maxConns: 8,
	}].refs, "a and b share the proxy of their bound")
	assert.NotSame(t, shared, srv.proxies[_plainTarget],
		"c, of another bound, has its own")
	assert.Len(t, m.proxy.pool.shared, 2)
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
