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

package network

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/core/szhttp/szhttptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// placesOf the options of a proxy whose connections hold places of quota.
func placesOf(quota szhttp.ConnQuota) szhttp.ReverseOptions {
	return szhttp.ReverseOptions{
		UpstreamDial: szhttp.UpstreamDial{Conns: quota},
	}
}

// closeIdle closes the idle connections of tr.
func closeIdle(t *testing.T, tr http.RoundTripper) {
	t.Helper()

	c, ok := tr.(interface{ CloseIdleConnections() })
	require.True(t, ok)
	c.CloseIdleConnections()
}

func TestTransportHoldsAPlacePerConnection(t *testing.T) {
	// without a body, a connection is idle once its response is there
	empty := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	one, other := httptest.NewServer(empty), httptest.NewTLSServer(empty)
	t.Cleanup(one.Close)
	t.Cleanup(other.Close)

	for name, newTransport := range _transports {
		t.Run(name, func(t *testing.T) {
			quota := &szhttptest.Quota{Most: 1}
			opts := placesOf(quota)
			opts.TLS = &tls.Config{InsecureSkipVerify: true}
			tr, next := newTransport(opts), newTransport(opts)

			require.NoError(t, get(tr, one.URL))
			require.NoError(t, get(tr, one.URL), "the same connection")
			assert.Equal(t, int64(1), quota.Held(), "kept idle")
			require.ErrorIs(t, get(next, other.URL), szhttp.ErrConnQuota)

			closeIdle(t, tr)
			assert.Zero(t, quota.Held(), "given back at once")
			require.NoError(t, get(next, other.URL))
			closeIdle(t, next)
			assert.Zero(t, quota.Held(), "over TLS too")
		})
	}
}

func TestTransportFailedDialHoldsNoPlace(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, lis.Close())
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)

	for name, newTransport := range _transports {
		t.Run(name, func(t *testing.T) {
			quota := &szhttptest.Quota{Most: 1}
			tr := newTransport(placesOf(quota))

			assert.Error(t, get(tr, "http://"+lis.Addr().String()))
			quota.AssertFreed(t)
			assert.Error(t, get(tr, "https://"+
				plain.Listener.Addr().String()), "no TLS there")
			quota.AssertFreed(t)
		})
	}
}

// TestTransportUpgradeHoldsAPlace a websocket holds its place until it ends.
func TestTransportUpgradeHoldsAPlace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Connection", "Upgrade")
			w.Header().Set(httpconst.HeaderUpgrade, "websocket")
			w.WriteHeader(http.StatusSwitchingProtocols)
			conn, _, err := http.NewResponseController(w).Hijack()
			if err == nil {
				_, _ = conn.Read(make([]byte, 1))
				_ = conn.Close()
			}
		}))
	t.Cleanup(srv.Close)
	quota := &szhttptest.Quota{Most: 1}
	tr := StandardTransporter(placesOf(quota))
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set(httpconst.HeaderUpgrade, "websocket")

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	closeIdle(t, tr)
	assert.Equal(t, int64(1), quota.Held(), "in use, not idle")

	require.NoError(t, resp.Body.Close())
	quota.AssertFreed(t)
}

// h3Over a transport reaching addr over HTTP/3 in the places of quota, and
// tcp instead when it cannot.
func h3Over(addr string, tcp http.RoundTripper, quota *szhttptest.Quota,
) *AltSvcTransport {
	tr := newH3Transport(addr, tcp)
	tr.places.quota = quota

	return tr
}

// TestAltSvcHoldsAPlacePerConnection the place of an idle QUIC connection is
// free as soon as it is closed: who closed it takes it next.
func TestAltSvcHoldsAPlacePerConnection(t *testing.T) {
	addr := h3Origin(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	quota, tcp := &szhttptest.Quota{Most: 1}, &fakeTransport{}
	tr := h3Over(addr, tcp, quota)

	for range 20 {
		require.NoError(t, get(tr, "https://origin.example.com/"))
		require.Equal(t, int64(1), quota.Held())
		tr.CloseIdleConnections()
		require.Zero(t, quota.Held())
	}

	assert.Zero(t, tcp.calls)
	tr.places.mu.Lock()
	defer tr.places.mu.Unlock()
	assert.Empty(t, tr.places.held)
}

// TestAltSvcPastTheQuota the request goes over TCP, which may have a
// connection already; the upstream is not at fault, so HTTP/3 is used again
// once there is a place.
func TestAltSvcPastTheQuota(t *testing.T) {
	addr := h3Origin(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	quota, tcp := &szhttptest.Quota{}, &fakeTransport{}
	tr := h3Over(addr, tcp, quota)

	require.NoError(t, get(tr, "https://origin.example.com/"))
	assert.Equal(t, 1, tcp.calls)

	quota.Most = 1
	require.NoError(t, get(tr, "https://origin.example.com/"))
	assert.Equal(t, 1, tcp.calls, "over HTTP/3")

	tr.CloseIdleConnections()
	quota.AssertFreed(t)
}

// TestAltSvcFailedDialHoldsNoPlace an upstream that does not answer QUIC.
func TestAltSvcFailedDialHoldsNoPlace(t *testing.T) {
	quota, tcp := &szhttptest.Quota{Most: 1}, &fakeTransport{}
	tr := h3Over(closedAddr(t), tcp, quota)

	require.NoError(t, get(tr, "https://origin.example.com/"))

	assert.Equal(t, 1, tcp.calls)
	assert.Zero(t, quota.Held())
}

// TestPassthroughHoldsAPlacePerConnection a connection past the quota is
// closed, and the place of one that ends serves the next.
func TestPassthroughHoldsAPlacePerConnection(t *testing.T) {
	backend, roots := tlsBackend(t)
	quota := &szhttptest.Quota{Most: 1}
	lis := listenSNI(t, func(string) (Passthrough, bool) {
		return Passthrough{
			Addrs:        []string{backend.Listener.Addr().String()},
			UpstreamDial: szhttp.UpstreamDial{Conns: quota},
		}, true
	})
	addr := lis.Addr().String()
	open, err := tls.Dial("tcp", addr,
		&tls.Config{ServerName: _backendName, RootCAs: roots})
	require.NoError(t, err)
	assert.Equal(t, int64(1), quota.Held())

	_, err = getOver(t, addr, _backendName, roots)
	require.Error(t, err)

	require.NoError(t, open.Close())
	quota.AssertFreed(t)
	code, err := getOver(t, addr, _backendName, roots)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, code)
	quota.AssertFreed(t)
}
