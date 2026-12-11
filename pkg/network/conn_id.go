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

package network

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"

	"github.com/sentinez/core/modules/szcontext"
	"github.com/sentinez/pkg/szlog"
)

// ConnHello returns the Hello of the connection a TLS handshake runs on:
// the one of the StdConn for TCP, of the connection context for QUIC, or
// nil for neither.
func ConnHello(chi *tls.ClientHelloInfo) *szcontext.Hello {
	if conn, ok := chi.Conn.(*StdConn); ok {
		return conn.Hello()
	}

	return szcontext.GetHello(chi.Context())
}

// stdConnId returns the kernel socket cookie of a TCP conn as 16 hex
// characters, or a random id when the cookie is unavailable.
func stdConnId(conn net.Conn) string {
	cookie, err := sockCookie(conn)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			szlog.Debugf("network: conn id: %v", err)
		}

		return newConnId()
	}

	return hex.EncodeToString(binary.BigEndian.AppendUint64(nil, cookie))
}

func newConnId() string {
	id := make([]byte, 8)
	_, _ = rand.Read(id)

	return hex.EncodeToString(id)
}
