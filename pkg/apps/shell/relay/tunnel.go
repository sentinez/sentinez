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

package relay

import (
	"context"
	"io"
	"net"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
)

const (
	// _maxTunnels the most connections at once; the next ones wait.
	_maxTunnels  = 16
	_dialTimeout = 5 * time.Second
)

// tunnel carries the connections of a listener to one address, as they
// are: the TLS is between the sandbox and the edge.
type tunnel struct {
	ln     net.Listener
	target string
	slots  chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
}

func newTunnel(ln net.Listener, target string) *tunnel {
	ctx, cancel := context.WithCancel(context.Background())

	return &tunnel{ln: ln, target: target,
		slots: make(chan struct{}, _maxTunnels), ctx: ctx, cancel: cancel}
}

// serve returns once closed, its connections ended.
func (t *tunnel) serve() {
	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		select {
		case t.slots <- struct{}{}:
		case <-t.ctx.Done():
			return
		}

		conn, err := t.ln.Accept()
		if err != nil {
			return
		}

		wg.Go(func() {
			defer func() { <-t.slots }()
			t.carry(conn)
		})
	}
}

func (t *tunnel) close() {
	t.cancel()
	_ = t.ln.Close()
}

// carry copies between from and the target until one of them, or the
// tunnel, is closed.
func (t *tunnel) carry(from net.Conn) {
	defer func() { _ = from.Close() }()

	dialer := net.Dialer{Timeout: _dialTimeout}
	to, err := dialer.DialContext(t.ctx, "tcp", t.target)
	if err != nil {
		szlog.Warnf("shell: relay to the edge: %v", err)
		return
	}
	defer func() { _ = to.Close() }()

	ctx, cancel := context.WithCancel(t.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		_ = from.Close()
		_ = to.Close()
	})
	defer stop()

	var wg sync.WaitGroup
	wg.Go(func() { copyHalf(to, from, cancel) })
	wg.Go(func() { copyHalf(from, to, cancel) })
	wg.Wait()
}

// copyHalf copies src to dst, then tells dst that nothing follows; a
// failure ends the other way too.
func copyHalf(dst, src net.Conn, fail func()) {
	_, err := io.Copy(dst, src)
	half, ok := dst.(interface{ CloseWrite() error })
	if err != nil || !ok || half.CloseWrite() != nil {
		fail()
	}
}
