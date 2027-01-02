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

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szcontext"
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

// ClientConn is the connection of a client, TCP or QUIC.
type ClientConn interface {
	// RemoteAddr the current address of the client: the one of a QUIC
	// connection may move to another (connection migration), told once
	// quic-go validated it.
	RemoteAddr() net.Addr
	// OnOpen calls fn once the address of the client is known to be its own:
	// at once for TCP, and for QUIC when the handshake is done, as the
	// address of a datagram may be forged. Never when it fails before. Call
	// it during the handshake.
	OnOpen(fn func())
	// OnClose calls fn once the connection is closed.
	OnClose(fn func())
}

var (
	_ ClientConn = (*StdConn)(nil)
	_ ClientConn = (*handshakeConn)(nil)
)

// HelloConn returns the connection a TLS handshake runs on. One that is
// neither a StdConn nor of a QuicListener never calls its OnClose.
func HelloConn(chi *tls.ClientHelloInfo) ClientConn {
	if conn, ok := chi.Conn.(*StdConn); ok {
		return conn
	}

	return &handshakeConn{
		first: chi.Conn.RemoteAddr(),
		quic:  quicConnOf(chi.Context()),
	}
}

// handshakeConn is a connection whose handshake is not on a StdConn.
type handshakeConn struct {
	// first the address the handshake began from
	first net.Addr
	quic  *quicConn // nil when not of a QuicListener
}

func (c *handshakeConn) RemoteAddr() net.Addr {
	if c.quic != nil {
		if conn := c.quic.conn.Load(); conn != nil {
			return conn.RemoteAddr()
		}
	}

	return c.first
}

func (c *handshakeConn) OnOpen(fn func()) {
	if c.quic == nil {
		fn()
		return
	}

	c.quic.onOpen.Store(&fn)
}

func (c *handshakeConn) OnClose(fn func()) {
	if c.quic != nil {
		context.AfterFunc(c.quic.ctx, fn)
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
