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
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

// _settle lets the last packets of a closed connection come.
const _settle = time.Second

// networks are where a client reaches the edge from: home, then other once
// it moved.
type networks struct {
	edge, home, other string
	// headers the bytes of the IP and UDP headers of a datagram
	headers int
	// size of a download, long enough to move in the middle
	size int64
}

var (
	_ipv4 = networks{edge: "192.0.2.1:443", home: "203.0.113.2",
		other: "198.51.100.2", headers: 20 + 8, size: 40 << 20}
	_ipv6 = networks{edge: "[2001:db8::1]:443", home: "2001:db8:1::2",
		other: "2001:db8:2::2", headers: 40 + 8, size: 40 << 20}
	// _lossy is _ipv4 for the checks of a lossy network, a slow one
	_lossy = networks{edge: _ipv4.edge, home: _ipv4.home,
		other: _ipv4.other, headers: _ipv4.headers, size: 4 << 20}
)

func tlsConfig() *tls.Config {
	return &tls.Config{ServerName: "shop.test",
		InsecureSkipVerify: true} //nolint:gosec // cert of the run
}

// counters of what goes through a socket.
type counters struct{ in, out, packetsIn, packetsOut atomic.Int64 }

func (c *counters) sent(n, headers int) {
	c.in.Add(int64(n + headers))
	c.packetsIn.Add(1)
}

func (c *counters) received(n, headers int) {
	c.out.Add(int64(n + headers))
	c.packetsOut.Add(1)
}

func (c *counters) traffic() traffic {
	return traffic{BytesIn: c.in.Load(), BytesOut: c.out.Load(),
		PacketsIn: c.packetsIn.Load(), PacketsOut: c.packetsOut.Load()}
}

// udpSocket counts its IP packets. It hides the *net.UDPConn from quic-go,
// so that each datagram goes through it alone, not merged.
type udpSocket struct {
	net.PacketConn
	udp     *net.UDPConn
	headers int
	counters
}

func (n networks) listen(ip string) (*udpSocket, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP(ip)})
	if err != nil {
		return nil, err
	}

	return &udpSocket{PacketConn: conn, udp: conn, headers: n.headers}, nil
}

func (s *udpSocket) ReadFrom(b []byte) (int, net.Addr, error) {
	n, addr, err := s.PacketConn.ReadFrom(b)
	if err == nil {
		s.received(n, s.headers)
	}

	return n, addr, err
}

func (s *udpSocket) WriteTo(b []byte, addr net.Addr) (int, error) {
	n, err := s.PacketConn.WriteTo(b, addr)
	if err == nil {
		s.sent(n, s.headers)
	}

	return n, err
}

// SetReadBuffer is what quic-go asks for a larger one with.
func (s *udpSocket) SetReadBuffer(n int) error { return s.udp.SetReadBuffer(n) }

// SetWriteBuffer is like SetReadBuffer.
func (s *udpSocket) SetWriteBuffer(n int) error {
	return s.udp.SetWriteBuffer(n)
}

// session is one QUIC connection to the edge, from the networks its client
// went through.
type session struct {
	networks
	http    *http3.Transport
	conn    *quic.Conn
	sockets []*udpSocket
}

func (n networks) dial() (*session, error) {
	socket, err := n.listen(n.home)
	if err != nil {
		return nil, err
	}

	edge, err := net.ResolveUDPAddr("udp", n.edge)
	if err != nil {
		return nil, err
	}

	s := &session{networks: n, sockets: []*udpSocket{socket}}
	tr := &quic.Transport{Conn: socket}
	s.http = &http3.Transport{
		TLSClientConfig: tlsConfig(),
		Dial: func(ctx context.Context, _ string, tlsConf *tls.Config,
			conf *quic.Config) (*quic.Conn, error) {
			var err error
			s.conn, err = tr.DialEarly(ctx, edge, tlsConf, conf)

			return s.conn, err
		},
	}

	return s, nil
}

// move goes on from ip: a connection migration.
func (s *session) move(ip string) error {
	socket, err := s.listen(ip)
	if err != nil {
		return err
	}

	s.sockets = append(s.sockets, socket)

	path, err := s.conn.AddPath(&quic.Transport{Conn: socket})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(),
		5*time.Second)
	defer cancel()

	if err := path.Probe(ctx); err != nil {
		return fmt.Errorf("probe: %w", err)
	}

	return path.Switch()
}

func (s *session) traffic() traffic {
	var total traffic
	for _, socket := range s.sockets {
		total = total.plus(socket.traffic(), 1)
	}

	return total
}

// close returns the traffic of the whole connection.
func (s *session) close() (traffic, error) {
	err := s.http.Close()
	time.Sleep(_settle)

	return s.traffic(), err
}

// download gets n.size bytes with tr, and calls halfway, unless nil, in the
// middle.
func (n networks) download(tr http.RoundTripper,
	halfway func() error) error {
	req, err := http.NewRequest(http.MethodGet,
		"https://shop.test/bytes?n="+strconv.FormatInt(n.size, 10), nil)
	if err != nil {
		return err
	}

	// what the WAF expects of a browser
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "*/*")

	resp, err := tr.RoundTrip(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("edge: %s", resp.Status)
	}

	if _, err = io.CopyN(io.Discard, resp.Body, n.size/2); err != nil {
		return err
	}

	if halfway != nil {
		if err := halfway(); err != nil {
			return err
		}
	}

	_, err = io.CopyN(io.Discard, resp.Body, n.size/2)

	return err
}
