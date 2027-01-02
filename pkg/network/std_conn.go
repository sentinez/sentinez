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
	"net"
	"sync/atomic"

	"github.com/sentinez/core/szcontext"
)

func newStdConn(conn net.Conn) *StdConn {
	return &StdConn{
		Id:   stdConnId(conn),
		Conn: conn,
	}
}

type StdConn struct {
	net.Conn
	Id string

	// pending what was read off Conn before (the client hello the
	// passthrough router peeked), served first by Read.
	pending []byte
	// hello what the TLS handshake of the conn found.
	hello szcontext.Hello

	// onClose what Close calls, once.
	onClose atomic.Pointer[func()]
}

// OnClose calls fn, instead of the one before, when the conn is closed.
func (c *StdConn) OnClose(fn func()) {
	c.onClose.Store(&fn)
}

// Hello what the TLS handshake of the conn found, filled by the handshake
// (ConnHello).
func (c *StdConn) Hello() *szcontext.Hello {
	return &c.hello
}

// NetConn the conn under c, as the one of a *tls.Conn.
func (c *StdConn) NetConn() net.Conn {
	return c.Conn
}

// Read implements net.Conn: the pending bytes, then the conn.
func (c *StdConn) Read(b []byte) (int, error) {
	if len(c.pending) != 0 {
		n := copy(b, c.pending)
		c.pending = c.pending[n:]

		return n, nil
	}

	return c.Conn.Read(b)
}

// CloseWrite half-closes the conn when it is TCP, else closes it.
func (c *StdConn) CloseWrite() error {
	return closeWrite(c.Conn)
}

func (c *StdConn) Close() error {
	if c == nil || c.Conn == nil {
		return nil
	}

	if fn := c.onClose.Swap(nil); fn != nil {
		(*fn)()
	}

	return c.Conn.Close()
}
