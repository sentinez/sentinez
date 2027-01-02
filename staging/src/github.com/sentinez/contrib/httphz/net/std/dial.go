/*
 * Copyright 2022 CloudWeGo Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package netstd

import (
	"crypto/tls"
	"net"
	"syscall"
	"time"

	"github.com/cloudwego/hertz/pkg/network"
	"github.com/sentinez/core/szhttp"
)

// ControlFunc is a net.Dialer.Control: it runs on each resolved address
// before it is connected to, and an error refuses it.
type ControlFunc func(network, address string, c syscall.RawConn) error

type dialer struct {
	control ControlFunc
	// conns gives each connection a place, held until it is closed; nil:
	// unbounded
	conns szhttp.ConnQuota
}

func (d *dialer) dial(n, address string,
	timeout time.Duration) (net.Conn, error) {
	nd := &net.Dialer{Timeout: timeout, Control: d.control}

	return szhttp.DialIn(d.conns, func() (net.Conn, error) {
		return nd.Dial(n, address)
	})
}

func (d *dialer) DialConnection(n, address string, timeout time.Duration, tlsConfig *tls.Config) (conn network.Conn, err error) {
	c, err := d.dial(n, address, timeout)
	if err != nil {
		return nil, err
	}
	if tlsConfig != nil {
		cTLS := tls.Client(c, tlsConfig)
		conn = newTLSConn(cTLS, 0)
		return
	}
	conn = newConn(c, 0)
	return
}

func (d *dialer) DialTimeout(network, address string, timeout time.Duration, tlsConfig *tls.Config) (conn net.Conn, err error) {
	conn, err = d.dial(network, address, timeout)
	return
}

func (d *dialer) AddTLS(conn network.Conn, tlsConfig *tls.Config) (network.Conn, error) {
	cTlS := tls.Client(conn, tlsConfig)
	err := cTlS.Handshake()
	if err != nil {
		return nil, err
	}
	conn = newTLSConn(cTlS, 0)
	return conn, nil
}

func NewDialer() network.Dialer {
	return &dialer{}
}

// NewControlDialer is NewDialer with control run before each connection, each
// holding a place of conns (nil: unbounded).
func NewControlDialer(control ControlFunc, conns szhttp.ConnQuota,
) network.Dialer {
	return &dialer{control: control, conns: conns}
}
