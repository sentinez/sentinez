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
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveWS a websocket handshake of uri through proxy, its path set to
// path as the router rewrites it.
func serveWS(proxy szhttp.ReverseProxy, uri, path string) {
	rc := app.NewContext(0)
	defer rc.Reset() // the end of the request, as the server does
	rc.Request.SetRequestURI(uri)
	rc.Request.Header.SetMethod(http.MethodGet)
	rc.Request.SetHost("edge.example.com")
	rc.Request.Header.Set("Connection", "Upgrade")
	rc.Request.Header.Set(httpconst.HeaderUpgrade, "websocket")
	rc.Request.Header.Set("Sec-WebSocket-Version", "13")
	rc.Request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")

	ctx := NewContext(context.Background(), rc, szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	ctx.SetPath([]byte(path))
	proxy.Serve(ctx)
}

func TestWSReverseProxyDialsTheUpstreamPath(t *testing.T) {
	tests := []struct {
		name     string
		giveURI  string
		givePath string
		want     string
	}{
		{"plain", "/api/ws", "/ws", "/ws"},
		{"query", "/api/ws?room=1", "/ws", "/ws?room=1"},
		{"escaped slash", "/api/rooms/a%2Fb", "/rooms/a%2Fb",
			"/rooms/a%2Fb"},
	}

	srv, uri := newURIOrigin(t)
	srv.Start()
	proxy, err := AcceptReverse(srv.URL, szhttp.ReverseOptions{})
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uri.Store("")

			serveWS(proxy, tt.giveURI, tt.givePath)

			assert.Equal(t, tt.want, uri.Load())
		})
	}
}

func TestWSReverseProxyDialsWithTheUpstreamTLS(t *testing.T) {
	srv, uri := newURIOrigin(t)
	srv.StartTLS()

	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	proxy, err := AcceptReverse(srv.URL,
		szhttp.ReverseOptions{TLS: &tls.Config{RootCAs: roots}})
	require.NoError(t, err)

	serveWS(proxy, "/api/ws", "/ws")

	assert.Equal(t, "/ws", uri.Load(), "the CA of the upstream TLS")
}
