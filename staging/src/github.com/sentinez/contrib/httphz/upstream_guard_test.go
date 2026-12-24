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

package httphz

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReverseProxyRefusesAnAddressNoUpstreamHas checks 0.0.0.0, which
// reaches the host itself.
func TestReverseProxyRefusesAnAddressNoUpstreamHas(t *testing.T) {
	srv, _ := countingOrigin(t, time.Millisecond)
	proxy, err := AcceptReverse(
		strings.Replace(srv.URL, "127.0.0.1", "0.0.0.0", 1),
		szhttp.ReverseOptions{MaxConns: 1})
	require.NoError(t, err)

	assert.Equal(t, http.StatusBadGateway, serve(proxy))
	// a refused connection is given back: the next one is refused, not
	// left waiting for a free one
	assert.Equal(t, http.StatusBadGateway, serve(proxy))
}

func TestWSReverseProxyRefusesAnAddressNoUpstreamHas(t *testing.T) {
	srv, uri := newURIOrigin(t)
	srv.Start()
	uri.Store("")
	proxy, err := AcceptReverse(
		strings.Replace(srv.URL, "127.0.0.1", "0.0.0.0", 1),
		szhttp.ReverseOptions{})
	require.NoError(t, err)

	serveWS(proxy, "/ws", "/ws")

	assert.Empty(t, uri.Load(), "the upstream gets no request")
}

func TestReverseProxyChecksWithTheGuard(t *testing.T) {
	srv, _ := countingOrigin(t, time.Millisecond)
	guard, err := szhttp.ParseUpstreamGuard(szhttp.UpstreamPrivate)
	require.NoError(t, err)

	tests := []struct {
		name      string
		giveGuard szhttp.UpstreamGuard
		want      int
	}{
		{"default", szhttp.UpstreamGuard{}, http.StatusNoContent},
		{"private refused", guard, http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, err := AcceptReverse(srv.URL,
				szhttp.ReverseOptions{Guard: tt.giveGuard})
			require.NoError(t, err)

			assert.Equal(t, tt.want, serve(proxy))
		})
	}
}
