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
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seats a szhttp.ConnQuota of most places, held the ones taken.
type seats struct {
	most int64
	held atomic.Int64
}

func (s *seats) Acquire() (func(), error) {
	if s.held.Add(1) > s.most {
		s.held.Add(-1)
		return nil, szhttp.ErrConnQuota
	}

	return func() { s.held.Add(-1) }, nil
}

// assertFreed asserts that every place of quota is given back, by now or
// soon.
func assertFreed(t *testing.T, quota *seats) {
	t.Helper()

	assert.Eventually(t, func() bool { return quota.held.Load() == 0 },
		5*time.Second, 5*time.Millisecond)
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
			quota := &seats{most: 1}
			opts := szhttp.ReverseOptions{Conns: quota,
				TLS: &tls.Config{InsecureSkipVerify: true}}
			tr, next := newTransport(opts), newTransport(opts)

			require.NoError(t, get(tr, one.URL))
			require.NoError(t, get(tr, one.URL), "the same connection")
			assert.Equal(t, int64(1), quota.held.Load(), "kept idle")
			require.ErrorIs(t, get(next, other.URL), szhttp.ErrConnQuota)

			closeIdle(t, tr)
			assert.Zero(t, quota.held.Load(), "given back at once")
			require.NoError(t, get(next, other.URL))
			closeIdle(t, next)
			assert.Zero(t, quota.held.Load(), "over TLS too")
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
			quota := &seats{most: 1}
			tr := newTransport(szhttp.ReverseOptions{Conns: quota})

			assert.Error(t, get(tr, "http://"+lis.Addr().String()))
			assertFreed(t, quota)
			assert.Error(t, get(tr, "https://"+
				plain.Listener.Addr().String()), "no TLS there")
			assertFreed(t, quota)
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
	quota := &seats{most: 1}
	tr := StandardTransporter(szhttp.ReverseOptions{Conns: quota})
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set(httpconst.HeaderUpgrade, "websocket")

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	closeIdle(t, tr)
	assert.Equal(t, int64(1), quota.held.Load(), "in use, not idle")

	require.NoError(t, resp.Body.Close())
	assertFreed(t, quota)
}

// h3Over a transport reaching addr over HTTP/3 in the places of quota, and
// tcp instead when it cannot.
func h3Over(addr string, tcp http.RoundTripper, quota *seats,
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
	quota, tcp := &seats{most: 1}, &fakeTransport{}
	tr := h3Over(addr, tcp, quota)

	for range 20 {
		require.NoError(t, get(tr, "https://origin.example.com/"))
		require.Equal(t, int64(1), quota.held.Load())
		tr.CloseIdleConnections()
		require.Zero(t, quota.held.Load())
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
	quota, tcp := &seats{}, &fakeTransport{}
	tr := h3Over(addr, tcp, quota)

	require.NoError(t, get(tr, "https://origin.example.com/"))
	assert.Equal(t, 1, tcp.calls)

	quota.most = 1
	require.NoError(t, get(tr, "https://origin.example.com/"))
	assert.Equal(t, 1, tcp.calls, "over HTTP/3")

	tr.CloseIdleConnections()
	assertFreed(t, quota)
}

// TestAltSvcFailedDialHoldsNoPlace an upstream that does not answer QUIC.
func TestAltSvcFailedDialHoldsNoPlace(t *testing.T) {
	quota, tcp := &seats{most: 1}, &fakeTransport{}
	tr := h3Over(closedAddr(t), tcp, quota)

	require.NoError(t, get(tr, "https://origin.example.com/"))

	assert.Equal(t, 1, tcp.calls)
	assert.Zero(t, quota.held.Load())
}

// TestPassthroughHoldsAPlacePerConnection a connection past the quota is
// closed, and the place of one that ends serves the next.
func TestPassthroughHoldsAPlacePerConnection(t *testing.T) {
	backend, roots := tlsBackend(t)
	quota := &seats{most: 1}
	lis := listenSNI(t, func(string) (Passthrough, bool) {
		return Passthrough{
			Addrs: []string{backend.Listener.Addr().String()},
			Conns: quota,
		}, true
	})
	addr := lis.Addr().String()
	open, err := tls.Dial("tcp", addr,
		&tls.Config{ServerName: _backendName, RootCAs: roots})
	require.NoError(t, err)
	assert.Equal(t, int64(1), quota.held.Load())

	_, err = getOver(t, addr, _backendName, roots)
	require.Error(t, err)

	require.NoError(t, open.Close())
	assertFreed(t, quota)
	code, err := getOver(t, addr, _backendName, roots)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, code)
	assertFreed(t, quota)
}
