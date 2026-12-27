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
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"

	"github.com/sentinez/core/szcontext"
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

// OnHelloClose calls fn once the connection a TLS handshake runs on is
// closed, or not at all when it is neither a StdConn nor of a QuicListener.
func OnHelloClose(chi *tls.ClientHelloInfo, fn func()) {
	if conn, ok := chi.Conn.(*StdConn); ok {
		conn.OnClose(fn)
		return
	}

	// the context of chi ends with the handshake, not with the connection
	q, ok := chi.Context().Value(_quicConnKey{}).(*quicConn)
	if ok {
		context.AfterFunc(q.ctx, fn)
	}
}

// HelloRemoteAddr returns what tells the address of the client of a TLS
// handshake, whenever it is called: the client of a QUIC connection may
// move to another one (connection migration), told once quic-go validated
// it.
func HelloRemoteAddr(chi *tls.ClientHelloInfo) func() net.Addr {
	if conn, ok := chi.Conn.(*StdConn); ok {
		return conn.RemoteAddr
	}

	first := chi.Conn.RemoteAddr()
	q, _ := chi.Context().Value(_quicConnKey{}).(*quicConn)

	return func() net.Addr {
		if q != nil {
			if conn := q.conn.Load(); conn != nil {
				return conn.RemoteAddr()
			}
		}

		return first
	}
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
