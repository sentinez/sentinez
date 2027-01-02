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

package network

import (
	"context"
	"crypto/tls"
	"sync"

	"github.com/quic-go/quic-go"
	"github.com/sentinez/core/szhttp"
)

// quicPlaces the places of a ConnQuota the QUIC connections of a transport
// hold, each given back once its connection is closed.
type quicPlaces struct {
	// quota nil: the connections are not bounded
	quota szhttp.ConnQuota

	mu   sync.Mutex
	held map[*quic.Conn]func()
}

func newQuicPlaces(quota szhttp.ConnQuota) *quicPlaces {
	return &quicPlaces{quota: quota, held: make(map[*quic.Conn]func())}
}

// dial returns the QUIC connection to addr, which holds a place until it is
// closed.
func (p *quicPlaces) dial(ctx context.Context, addr string,
	tlsConf *tls.Config, conf *quic.Config) (*quic.Conn, error) {
	if p.quota == nil {
		return quic.DialAddrEarly(ctx, addr, tlsConf, conf)
	}

	release, err := p.quota.Acquire()
	if err != nil {
		return nil, err
	}

	conn, err := quic.DialAddrEarly(ctx, addr, tlsConf, conf)
	if err != nil {
		release()
		return nil, err
	}

	p.mu.Lock()
	p.held[conn] = release
	p.mu.Unlock()
	context.AfterFunc(conn.Context(), func() { p.leave(conn) })

	return conn, nil
}

// leave gives back the place of conn, once.
func (p *quicPlaces) leave(conn *quic.Conn) {
	p.mu.Lock()
	release, ok := p.held[conn]
	delete(p.held, conn)
	p.mu.Unlock()

	if ok {
		release()
	}
}

// sweep gives back the places of the connections closed by now, rather than
// soon after: who closed them to make room takes one next.
func (p *quicPlaces) sweep() {
	var closed []*quic.Conn

	p.mu.Lock()
	for conn := range p.held {
		if conn.Context().Err() != nil {
			closed = append(closed, conn)
		}
	}
	p.mu.Unlock()

	for _, conn := range closed {
		p.leave(conn)
	}
}
