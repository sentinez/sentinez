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
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/require"
)

// serveTLS serves fn on a Hertz server over TLS, and returns its address.
func serveTLS(t *testing.T, fn szhttp.RequestHandler) string {
	t.Helper()

	certs := httptest.NewTLSServer(nil)
	certs.Close()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := NewServer(&settingpb.Config{})
	srv.Handle(fn)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.ListenAndServe(lis.Addr().String(),
			szhttp.WithStdListener(lis),
			szhttp.WithTLSConfig(
				&tls.Config{Certificates: certs.TLS.Certificates}),
			szhttp.WithOnStdConnect(
				func(ctx context.Context, _ net.Conn) context.Context {
					return ctx
				}))
	}()
	t.Cleanup(func() {
		_ = lis.Close()
		<-done
	})

	return lis.Addr().String()
}

// clientOf a client of serveTLS naming sni in its handshakes, over HTTP/2
// if h2, else HTTP/1.1.
func clientOf(t *testing.T, sni string, h2 bool) *http.Client {
	t.Helper()

	transport := &http.Transport{
		ForceAttemptHTTP2: h2,
		TLSClientConfig: &tls.Config{
			ServerName:         sni,
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
		},
	}
	t.Cleanup(transport.CloseIdleConnections)

	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}
