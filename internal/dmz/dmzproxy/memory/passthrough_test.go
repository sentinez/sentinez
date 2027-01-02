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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _passthrough the mode of the resources the listener forwards the
// connections of.
const _passthrough = edgepb.TlsMode_TLS_MODE_PASSTHROUGH

// loadMode loads st into a fresh store.
func loadMode(t *testing.T, st *edgepb.Setting) *Memory {
	t.Helper()

	m, _ := upstreamStore(nil)
	m.load("rsrc_1", st)
	require.True(t, loadedNs(m, _upstreamNs))

	return m
}

func TestPassthroughResolvesUpstreams(t *testing.T) {
	st := modeSetting(_passthrough, edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS)
	st.Ingress.Resource.Locations = append(st.Ingress.Resource.Locations,
		&edgepb.Location{Location: "/api", ProxyPass: []*edgepb.Upstream{
			{Server: _upstreamServer}, {Server: "10.0.0.2"}, {Server: ""},
		}})
	m := loadMode(t, st)

	got, ok := m.Passthrough("MTLS.example.com")

	require.True(t, ok)
	assert.Equal(t, []string{_upstreamServer + ":443", "10.0.0.2:443"},
		got.Addrs)
	assert.Nil(t, got.Conns, "no limit")
}

func TestPassthroughSkipsOtherDomains(t *testing.T) {
	tests := []struct {
		name     string
		giveMode edgepb.TlsMode
		giveName string
	}{
		{"terminate", edgepb.TlsMode_TLS_MODE_TERMINATE, _upstreamNs},
		{"re-encrypt", edgepb.TlsMode_TLS_MODE_REENCRYPT, _upstreamNs},
		{"unspecified", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, _upstreamNs},
		{"unknown domain", _passthrough, "other.example.com"},
		{"no server name", _passthrough, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loadMode(t, modeSetting(tt.giveMode,
				edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

			_, ok := m.Passthrough(tt.giveName)

			assert.False(t, ok)
		})
	}
}

func TestPassthroughDroppedWhenModeChanges(t *testing.T) {
	m := loadMode(t, modeSetting(_passthrough,
		edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

	m.load("rsrc_1", modeSetting(edgepb.TlsMode_TLS_MODE_REENCRYPT,
		edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

	_, ok := m.Passthrough(_upstreamNs)
	assert.False(t, ok)
}
