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

package quichttpx

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/require"
)

// h3Origin an https origin serving websockets, which advertises HTTP/3
// (served too) on every response.
func h3Origin(t *testing.T) *httptest.Server {
	t.Helper()

	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)

	udpAddr, ok := udp.LocalAddr().(*net.UDPAddr)
	require.True(t, ok)

	altSvc := `h3=":` + strconv.Itoa(udpAddr.Port) + `"; ma=60`
	handler := wsHandler(altSvc)

	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	h3 := &http3.Server{
		Handler: handler,
		TLSConfig: http3.ConfigureTLSConfig(
			&tls.Config{Certificates: srv.TLS.Certificates}),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = h3.Serve(udp)
	}()
	t.Cleanup(func() {
		_ = h3.Close()
		<-done
	})

	return srv
}

// wsHandler answers a websocket handshake with the upgrade, any other
// request with 204, each with altSvc.
func wsHandler(altSvc string) http.Handler {
	var upgrader websocket.Upgrader

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(httpconst.HeaderAltSvc, altSvc)
		if r.Header.Get(httpconst.HeaderUpgrade) == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = conn.Close()
	})
}

// edge an http server proxying every request through proxy.
func edge(t *testing.T, proxy szhttp.ReverseProxy) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()

			proxy.Serve(ctx)
		}))
	t.Cleanup(srv.Close)

	return srv
}

func TestReverseProxyUpgradesOverTCP(t *testing.T) {
	origin := h3Origin(t)
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	proxy, err := AcceptReverse(origin.URL,
		szhttp.ReverseOptions{TLS: &tls.Config{RootCAs: roots}})
	require.NoError(t, err)
	srv := edge(t, proxy)

	// the first answer advertises h3, the second comes over it
	for range 2 {
		resp, err := http.Get(srv.URL + "/")
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}

	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)

	require.NoError(t, err)
	require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
	require.NoError(t, conn.Close())
}
