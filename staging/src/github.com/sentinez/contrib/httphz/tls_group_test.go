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
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// priorKnowledge a client of the server at addr sending HTTP/2 over TLS
// without naming it in the handshake (ALPN).
func priorKnowledge(t *testing.T, addr string) *http.Client {
	t.Helper()

	transport := &http.Transport{
		Protocols: new(http.Protocols),
		DialContext: func(ctx context.Context, _, _ string,
		) (net.Conn, error) {
			dialer := tls.Dialer{Config: &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // self-signed cert
			}}

			return dialer.DialContext(ctx, "tcp", addr)
		},
	}
	transport.Protocols.SetUnencryptedHTTP2(true)
	t.Cleanup(transport.CloseIdleConnections)

	return &http.Client{Transport: transport}
}

// TestTLSGroup the group is the one of the TLS conn, whatever carries the
// request on it.
func TestTLSGroup(t *testing.T) {
	addr := serveTLS(t, func(ctx szhttp.Context) error {
		return szhttp.String(ctx, http.StatusOK,
			[]byte(szhttp.TLSGroupName(ctx.TLSGroup())))
	})

	tests := []struct {
		name      string
		give      *http.Client
		giveURL   string
		wantProto int
	}{
		{"http1", clientOf(t, "", false), "https://" + addr, 1},
		{"http2", clientOf(t, "", true), "https://" + addr, 2},
		{"http2 without alpn", priorKnowledge(t, addr),
			"http://" + addr, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := tt.give.Get(tt.giveURL)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, tt.wantProto, resp.ProtoMajor)
			assert.Equal(t, "X25519MLKEM768", string(body))
		})
	}
}

func TestTLSGroup_Plain(t *testing.T) {
	ctx := NewContext(context.Background(), app.NewContext(0),
		szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	assert.Zero(t, ctx.TLSGroup())
}
