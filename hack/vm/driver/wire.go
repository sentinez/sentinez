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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// _wireSocket gives the wireCount so far to who connects.
	_wireSocket = "/run/wire.sock"
	// _wireBuffer keeps the packets the counter did not read yet.
	_wireBuffer = 64 << 20
	_edgePort   = 443
)

// wireCount is what went through the link of the dataplane, by protocol.
type wireCount struct {
	QUIC traffic `json:"quic"`
	TCP  traffic `json:"tcp"`
	// Missed the packets the counter had no room for
	Missed uint32 `json:"missed"`
}

// wire counts the packets of the edge on an interface, as tcpdump sees them.
type wire struct {
	fd        int
	quic, tcp counters
}

// serveWire counts the packets of the interface name.
func serveWire(name string) error {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return err
	}

	all := binary.BigEndian.Uint16(
		binary.NativeEndian.AppendUint16(nil, unix.ETH_P_ALL))

	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_DGRAM, int(all))
	if err != nil {
		return fmt.Errorf("packet socket: %w", err)
	}

	err = errors.Join(
		unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUFFORCE,
			_wireBuffer),
		unix.Bind(fd, &unix.SockaddrLinklayer{
			Protocol: all, Ifindex: iface.Index}))
	if err != nil {
		return err
	}

	lis, err := net.Listen("unix", _wireSocket)
	if err != nil {
		return err
	}

	w := &wire{fd: fd}
	errs := make(chan error, 2)
	go func() { errs <- w.read() }()
	go func() { errs <- w.serve(lis) }()

	return <-errs
}

func (w *wire) read() error {
	packet := make([]byte, 128) // the headers are enough
	for {
		n, _, err := unix.Recvfrom(w.fd, packet, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			return err
		}

		w.count(packet[:n])
	}
}

// count adds packet, an IP one, when it is from or to the edge.
func (w *wire) count(packet []byte) {
	if len(packet) < 40 {
		return
	}

	var (
		size, header int
		protocol     byte
	)

	switch packet[0] >> 4 {
	case 4:
		size = int(binary.BigEndian.Uint16(packet[2:]))
		header, protocol = int(packet[0]&0xf)*4, packet[9]
	case 6:
		size = 40 + int(binary.BigEndian.Uint16(packet[4:]))
		header, protocol = 40, packet[6]
	}

	to := map[byte]*counters{
		unix.IPPROTO_UDP: &w.quic, unix.IPPROTO_TCP: &w.tcp}[protocol]
	if to == nil || len(packet) < header+4 {
		return
	}

	switch uint16(_edgePort) {
	case binary.BigEndian.Uint16(packet[header+2:]):
		to.sent(size, 0)
	case binary.BigEndian.Uint16(packet[header:]):
		to.received(size, 0)
	}
}

func (w *wire) serve(lis net.Listener) error {
	var missed uint32
	for {
		conn, err := lis.Accept()
		if err != nil {
			return err
		}

		// reading them sets them back to 0
		stats, err := unix.GetsockoptTpacketStats(w.fd, unix.SOL_PACKET,
			unix.PACKET_STATISTICS)
		if err != nil {
			return err
		}

		missed += stats.Drops
		err = json.NewEncoder(conn).Encode(wireCount{Missed: missed,
			QUIC: w.quic.traffic(), TCP: w.tcp.traffic()})

		if err = errors.Join(err, conn.Close()); err != nil {
			return err
		}
	}
}

// readWire returns what went through the link of the dataplane so far.
func readWire(protocol string) (traffic, error) {
	conn, err := net.DialTimeout("unix", _wireSocket, time.Second)
	if err != nil {
		return traffic{}, err
	}
	defer func() { _ = conn.Close() }()

	var count wireCount
	if err := json.NewDecoder(conn).Decode(&count); err != nil {
		return traffic{}, fmt.Errorf("wire: %w", err)
	}

	if count.Missed != 0 {
		return traffic{}, fmt.Errorf("wire: %d packets not counted",
			count.Missed)
	}

	if protocol == "tcp" {
		return count.TCP, nil
	}

	return count.QUIC, nil
}
