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

package szhttp

import (
	"errors"
	"net"
	"sync"
)

// ErrConnQuota a connection refused by a ConnQuota without a place left.
var ErrConnQuota = errors.New("no place left for another connection")

// ConnQuota bounds the connections of those that share it, whatever upstream
// they are made to.
type ConnQuota interface {
	// Acquire takes a place for a connection about to be dialed, or fails
	// with ErrConnQuota. release gives it back, once the connection is
	// closed.
	Acquire() (release func(), err error)
}

// DialIn returns the connection dial makes, which holds a place of quota
// until it is closed. A nil quota bounds nothing: the connection is the one
// of dial.
func DialIn(quota ConnQuota, dial func() (net.Conn, error),
) (net.Conn, error) {
	if quota == nil {
		return dial()
	}

	release, err := quota.Acquire()
	if err != nil {
		return nil, err
	}

	conn, err := dial()
	if err != nil {
		release()
		return nil, err
	}

	return &placedConn{Conn: conn, release: sync.OnceFunc(release)}, nil
}

// placedConn a connection holding a place of a ConnQuota.
type placedConn struct {
	net.Conn

	release func()
}

// Close gives the place back, once however many times it is called.
func (c *placedConn) Close() error {
	defer c.release()

	return c.Conn.Close()
}

// CloseWrite half-closes the connection when it can, as the one it wraps: a
// proxied upgrade ends each way on its own.
func (c *placedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}

	return errors.ErrUnsupported
}
