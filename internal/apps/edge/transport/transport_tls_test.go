// Copyright 2026 Sentinéz Labs.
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

package transport

import (
	"context"
	"crypto/tls"
	"strings"
	"testing"

	"github.com/sentinez/core/modules/szcontext"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStdKeepsHelloOnConn(t *testing.T) {
	lis, err := network.StdListen("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	go func() {
		client, err := tls.Dial("tcp", lis.Addr().String(), &tls.Config{
			ServerName:         "localhost",
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
		})
		if err == nil {
			_ = client.Close()
		}
	}()

	conn, err := lis.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	tlsConn := tls.Server(conn, newServerTLSConfig(t))
	require.NoError(t, tlsConn.Handshake())

	h := szcontext.GetHello(
		OnStandardConnect(context.Background(), tlsConn))
	require.NotNil(t, h)
	assert.True(t, strings.HasPrefix(h.JA4, "t13"), h.JA4)
}
