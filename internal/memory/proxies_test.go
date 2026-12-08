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

// modeSetting the setting of upstreamSetting in TLS mode, its upstream
// of protocol.
func modeSetting(mode edgepb.TlsMode,
	protocol edgepb.ProxyProtocol) *edgepb.Setting {
	st := upstreamSetting(nil)
	st.Ingress.Resource.TlsMode = mode
	st.Ingress.Resource.Locations[0].ProxyPass[0].Protocol = protocol

	return st
}

func TestLoadReverseProxyTargetOfTlsMode(t *testing.T) {
	const (
		http  = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP
		https = edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS
	)

	tests := []struct {
		name         string
		giveMode     edgepb.TlsMode
		giveProtocol edgepb.ProxyProtocol
		wantTarget   string
	}{
		{"unspecified, http", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, http,
			"http://" + _upstreamServer},
		{"unspecified, https", edgepb.TlsMode_TLS_MODE_UNSPECIFIED, https,
			"https://" + _upstreamServer},
		{"terminate", edgepb.TlsMode_TLS_MODE_TERMINATE, https,
			"http://" + _upstreamServer},
		{"re-encrypt", edgepb.TlsMode_TLS_MODE_REENCRYPT, http,
			"https://" + _upstreamServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, srv := upstreamStore(t, nil)

			err := m.loadReverseProxy(modeSetting(tt.giveMode, tt.giveProtocol))

			require.NoError(t, err)
			assert.Contains(t, srv.confs, tt.wantTarget)
			assert.Len(t, srv.confs, 1)
		})
	}
}

func TestLoadReverseProxyPassthroughHasNone(t *testing.T) {
	m, _ := upstreamStore(t, nil)
	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))

	err := m.loadReverseProxy(modeSetting(_passthrough,
		edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTPS))

	require.NoError(t, err)
	_, ok := m.proxy.rev.Load(_upstreamNs, _upstreamServer)
	assert.False(t, ok, "the previous proxy is dropped")
}

func TestLoadReverseProxySharesPlainProxies(t *testing.T) {
	m, srv := upstreamStore(t, nil)
	other := upstreamSetting(nil)
	other.Ingress.Resource.Domain = "other.example.com"
	t.Cleanup(func() { m.proxy.rev.Delete("other.example.com") })

	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))
	clear(srv.confs)
	require.NoError(t, m.loadReverseProxy(upstreamSetting(nil)))
	require.NoError(t, m.loadReverseProxy(other))

	assert.Empty(t, srv.confs, "built once, then reused")
	_, ok := m.proxy.rev.Load("other.example.com", _upstreamServer)
	assert.True(t, ok)
}
