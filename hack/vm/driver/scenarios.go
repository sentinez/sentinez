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

package main

import (
	"context"
	"net"
	"net/http"
	"time"
)

// _looked is longer than the edge takes to see that a client moved (5s).
const _looked = 7 * time.Second

// stay downloads from one network.
func (n networks) stay() (traffic, error) {
	s, err := n.dial()
	if err != nil {
		return traffic{}, err
	}

	if err := s.download(s.http, nil); err != nil {
		return traffic{}, err
	}

	return s.close()
}

// moveTwice moves in the middle of two downloads, and goes on after each.
func (n networks) moveTwice() (traffic, error) {
	s, err := n.dial()
	if err != nil {
		return traffic{}, err
	}

	for _, ip := range []string{n.other, n.home} {
		err := s.download(s.http, func() error { return s.move(ip) })
		if err != nil {
			return traffic{}, err
		}

		time.Sleep(_looked)
	}

	if err := s.download(s.http, nil); err != nil {
		return traffic{}, err
	}

	return s.close()
}

// moveAndClose closes before the edge looks at the address again.
func (n networks) moveAndClose() (traffic, error) {
	s, err := n.dial()
	if err != nil {
		return traffic{}, err
	}

	err = s.download(s.http, func() error { return s.move(n.other) })
	if err != nil {
		return traffic{}, err
	}

	return s.close()
}

// restart has the dataplane restart just after the client moved, before the
// edge tells it.
func (n networks) restart() (traffic, error) {
	s, err := n.dial()
	if err != nil {
		return traffic{}, err
	}

	err = s.download(s.http, func() error { return s.move(n.other) })
	if err != nil {
		return traffic{}, err
	}

	if err := restartDataplane(); err != nil {
		return traffic{}, err
	}

	if err := s.download(s.http, nil); err != nil {
		return traffic{}, err
	}

	return s.close()
}

// tcpHeaders the bytes of the IP and TCP headers of a segment, with its
// timestamps.
func (n networks) tcpHeaders() int64 {
	return int64(n.headers - 8 + 20 + 12)
}

// overTCP downloads over HTTP/2: the client only sees what TCP carries, not
// the packets.
func (n networks) overTCP() (traffic, error) {
	var count counters
	tr := &http.Transport{
		TLSClientConfig: tlsConfig(), ForceAttemptHTTP2: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn,
			error) {
			conn, err := new(net.Dialer).DialContext(ctx, "tcp", n.edge)
			return &tcpSocket{Conn: conn, count: &count}, err
		},
	}

	if err := n.download(tr, nil); err != nil {
		return traffic{}, err
	}

	tr.CloseIdleConnections()
	time.Sleep(_settle)

	return count.traffic(), nil
}

// tcpSocket counts what TCP carries.
type tcpSocket struct {
	net.Conn
	count *counters
}

func (s *tcpSocket) Read(b []byte) (int, error) {
	n, err := s.Conn.Read(b)
	s.count.received(n, 0)

	return n, err
}

func (s *tcpSocket) Write(b []byte) (int, error) {
	n, err := s.Conn.Write(b)
	s.count.sent(n, 0)

	return n, err
}
