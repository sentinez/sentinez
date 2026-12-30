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
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func denyConfig(value string) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_UPSTREAM_DENY.String(): value,
	}}
}

func TestUpstreamGuardRejectsInvalid(t *testing.T) {
	_, err := upstreamGuard(denyConfig("everything"))

	assert.ErrorContains(t, err, "SZ_UPSTREAM_DENY")
}

// TestProxiesAreMadeWithTheGuard checks the shared proxies and the own
// ones of a namespace.
func TestProxiesAreMadeWithTheGuard(t *testing.T) {
	sealer := newTestSealer(t)
	tests := []struct {
		name string
		give *edgepb.Setting
	}{
		{"shared", upstreamSetting(nil)},
		{"own", ownSetting(t, sealer)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			guard, err := upstreamGuard(denyConfig("10.0.0.0/8"))
			require.NoError(t, err)
			m, _ := upstreamStore(t, sealer)
			m.proxy.guard = guard
			var got szhttp.UpstreamGuard
			m.proxy.maker = func(_ string, opts szhttp.ReverseOptions,
			) (szhttp.ReverseProxy, error) {
				got = opts.Guard

				return &closeProxy{}, nil
			}

			require.NoError(t, m.loadReverseProxy(tt.give))

			assert.ErrorIs(t, got.Check(netip.MustParseAddr("10.0.0.1")),
				szhttp.ErrUpstreamAddr)
		})
	}
}
