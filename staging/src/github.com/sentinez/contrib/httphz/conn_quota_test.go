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

package httphz

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/szhttptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// placesOf the options of a proxy whose connections hold places of quota.
func placesOf(quota szhttp.ConnQuota) szhttp.ReverseOptions {
	return szhttp.ReverseOptions{
		TLS:          &tls.Config{InsecureSkipVerify: true},
		UpstreamDial: szhttp.UpstreamDial{Conns: quota},
	}
}

func TestReverseProxyHoldsAPlacePerConnection(t *testing.T) {
	plain, _ := countingOrigin(t, 0)
	secure := httptest.NewTLSServer(plain.Config.Handler)
	t.Cleanup(secure.Close)
	quota := &szhttptest.Quota{Most: 1}
	opts := placesOf(quota)
	one, err := AcceptReverse(plain.URL, opts)
	require.NoError(t, err)
	other, err := AcceptReverse(secure.URL, opts)
	require.NoError(t, err)

	assert.Equal(t, http.StatusNoContent, serve(one))
	assert.Equal(t, http.StatusNoContent, serve(one), "the same connection")
	assert.Equal(t, int64(1), quota.Held(), "kept idle")
	assert.Equal(t, http.StatusBadGateway, serve(other))

	one.CloseIdleConnections()
	assert.Zero(t, quota.Held(), "given back at once")
	assert.Equal(t, http.StatusNoContent, serve(other))
	other.CloseIdleConnections()
	assert.Zero(t, quota.Held(), "over TLS too")
}

func TestReverseProxyFailedDialHoldsNoPlace(t *testing.T) {
	plain, _ := countingOrigin(t, 0)
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()

	for name, target := range map[string]string{
		"refused": down.URL,
		"no TLS":  "https://" + plain.Listener.Addr().String(),
	} {
		t.Run(name, func(t *testing.T) {
			quota := &szhttptest.Quota{Most: 1}
			proxy, err := AcceptReverse(target, placesOf(quota))
			require.NoError(t, err)

			assert.Equal(t, http.StatusBadGateway, serve(proxy))
			quota.AssertFreed(t)
		})
	}
}

// TestWSReverseProxyHoldsAPlace a websocket holds its place until it ends,
// the one past the quota is refused, and a handshake the origin refuses holds
// none.
func TestWSReverseProxyHoldsAPlace(t *testing.T) {
	origin, quota := newWSOrigin(t), &szhttptest.Quota{Most: 1}
	addr := serveWSProxyWith(t, origin, placesOf(quota))

	_, _, err := dialWS(t, addr, "/refused", nil)
	require.Error(t, err)
	quota.AssertFreed(t)

	conn, _, err := dialWS(t, addr, "/ws", nil)
	require.NoError(t, err)
	assertEchoes(t, conn, "hello")
	assert.Equal(t, int64(1), quota.Held())

	_, resp, err := dialWS(t, addr, "/ws", nil)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)

	require.NoError(t, conn.Close())
	quota.AssertFreed(t)
}
