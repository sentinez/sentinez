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

package network

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/quic-go/quic-go"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unspecifiedOf the address of srv through 0.0.0.0, which reaches the
// host itself and no upstream may have.
func unspecifiedOf(t *testing.T, srv *httptest.Server) string {
	t.Helper()

	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	return net.JoinHostPort("0.0.0.0", u.Port())
}

func TestTransportRefusesAnAddressNoUpstreamHas(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	for name, tr := range map[string]http.RoundTripper{
		"std":  StandardTransporter(szhttp.ReverseOptions{}),
		"quic": NewAltSvcTransport(szhttp.ReverseOptions{}),
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, get(tr, srv.URL), "loopback is allowed")
			assert.Error(t, get(tr, "http://"+unspecifiedOf(t, srv)))
		})
	}
}

func TestPassthroughRefusesAnAddressNoUpstreamHas(t *testing.T) {
	backend, roots := tlsBackend(t)
	addr := unspecifiedOf(t, backend)
	lis := listenSNI(t, passTo(true, addr))

	_, err := getOver(t, lis.Addr().String(), _backendName, roots)

	assert.Error(t, err)
}

// privateGuard the guard of a shared edge.
func privateGuard(t *testing.T) szhttp.UpstreamGuard {
	t.Helper()

	guard, err := szhttp.ParseUpstreamGuard(szhttp.UpstreamPrivate)
	require.NoError(t, err)

	return guard
}

// TestTransportChecksTheResolvedAddress checks a name, which only its
// resolution tells the address of.
func TestTransportChecksTheResolvedAddress(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	target := "http://localhost:" + u.Port()

	opts := szhttp.ReverseOptions{
		UpstreamDial: szhttp.UpstreamDial{Guard: privateGuard(t)},
	}
	err = get(StandardTransporter(opts), target)

	assert.ErrorIs(t, err, szhttp.ErrUpstreamAddr)
}

// TestAltSvcChecksTheAlternative checks the address an upstream moves
// HTTP/3 to.
func TestAltSvcChecksTheAlternative(t *testing.T) {
	tr := NewAltSvcTransport(szhttp.ReverseOptions{})
	tr.altAddr = "169.254.169.254:443"

	_, err := tr.dialH3(t.Context(), "origin.example.com:443", nil,
		&quic.Config{})

	assert.ErrorIs(t, err, szhttp.ErrUpstreamAddr)
}

func TestPassthroughChecksWithTheGuard(t *testing.T) {
	backend, roots := tlsBackend(t)
	to := Passthrough{
		Addrs:        []string{backend.Listener.Addr().String()},
		UpstreamDial: szhttp.UpstreamDial{Guard: privateGuard(t)},
	}
	lis := listenSNI(t, func(string) (Passthrough, bool) {
		return to, true
	})

	_, err := getOver(t, lis.Addr().String(), _backendName, roots)

	assert.Error(t, err)
}
