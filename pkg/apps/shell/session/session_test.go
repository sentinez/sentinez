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

package session

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

const _testTimeout = 5 * time.Second

type dialer struct{}

func (dialer) Dial(addr string) (*grpc.ClientConn, error) {
	return connection.Conn(addr)
}

// fakeBox a sandbox whose shell prints back what is typed, and exits on
// "exit".
type fakeBox struct {
	startErr error
	onStart  func()
	shell    net.Conn
	sizes    chan [2]uint16
	closed   chan struct{}
}

func newFakeBox() *fakeBox {
	return &fakeBox{sizes: make(chan [2]uint16, 1),
		closed: make(chan struct{})}
}

func (b *fakeBox) Check(context.Context) error { return nil }

func (b *fakeBox) Sweep(context.Context, func(string) bool) error {
	return nil
}

func (b *fakeBox) Prepare(context.Context, string) (sandbox.Sandbox,
	error) {
	return b, nil
}

func (b *fakeBox) Relay() netip.Addr {
	return netip.MustParseAddr("127.9.8.7")
}

func (b *fakeBox) Subnet() netip.Prefix {
	return netip.MustParsePrefix("127.0.0.0/8")
}

func (b *fakeBox) Start(context.Context, []string) (sandbox.Terminal,
	error) {
	if b.onStart != nil {
		b.onStart()
	}

	if b.startErr != nil {
		return nil, b.startErr
	}

	term, shell := net.Pipe()
	b.shell = shell
	go func() {
		defer func() { _ = shell.Close() }()
		buf := make([]byte, 64)
		for {
			n, err := shell.Read(buf)
			if err != nil || string(buf[:n]) == "exit" {
				return
			}
			_, _ = shell.Write(buf[:n])
		}
	}()

	return &fakeTerminal{Conn: term, sizes: b.sizes}, nil
}

func (b *fakeBox) Close(ctx context.Context) error {
	close(b.closed)

	return ctx.Err()
}

type fakeTerminal struct {
	net.Conn
	sizes chan [2]uint16
}

func (t *fakeTerminal) Resize(_ context.Context, cols, rows uint16) error {
	t.sizes <- [2]uint16{cols, rows}

	return nil
}

// fakeBrowser a browser the test types in.
type fakeBrowser struct {
	typed   chan Event
	printed chan string
	gone    chan struct{}
	once    sync.Once
}

func newFakeBrowser() *fakeBrowser {
	return &fakeBrowser{typed: make(chan Event),
		printed: make(chan string, 1), gone: make(chan struct{})}
}

func (b *fakeBrowser) Ready() error { return nil }

func (b *fakeBrowser) Receive() (Event, error) {
	select {
	case e := <-b.typed:
		return e, nil
	case <-b.gone:
		return Event{}, io.ErrUnexpectedEOF
	}
}

func (b *fakeBrowser) Write(p []byte) (int, error) {
	select {
	case b.printed <- string(p):
		return len(p), nil
	case <-b.gone:
		return 0, io.ErrClosedPipe
	}
}

func (b *fakeBrowser) Close(error) { b.once.Do(func() { close(b.gone) }) }

// start runs a shell of box for browser, and returns what Run returns.
func start(t *testing.T, m *Manager, browser Browser) <-chan error {
	t.Helper()

	ticket, err := m.Book(nodes.Node{GRPC: "127.0.0.1:1"}, "user")
	require.NoError(t, err)
	s, err := m.Claim(ticket)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- s.Run(browser) }()

	return done
}

// assertEnds checks that the shell ends with want and leaves nothing.
func assertEnds(t *testing.T, m *Manager, box *fakeBox,
	done <-chan error, want error) {
	t.Helper()

	select {
	case err := <-done:
		require.ErrorIs(t, err, want)
	case <-time.After(_testTimeout):
		require.Fail(t, "the shell did not end")
	}

	select {
	case <-box.closed:
	default:
		assert.Fail(t, "the sandbox was not removed")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	assert.Empty(t, m.running)
}

func TestRun(t *testing.T) {
	box, browser := newFakeBox(), newFakeBrowser()
	m := NewManager(box, dialer{})
	done := start(t, m, browser)

	browser.typed <- Event{Cols: 80, Rows: 24}
	assert.Equal(t, [2]uint16{80, 24}, <-box.sizes)
	browser.typed <- Event{Input: []byte("ls")}
	assert.Equal(t, "ls", <-browser.printed)
	browser.typed <- Event{Input: []byte("exit")}

	assertEnds(t, m, box, done, nil)
}

func TestRun_Ends(t *testing.T) {
	failed := errors.New("no image")

	tests := []struct {
		name string
		give func(m *Manager, box *fakeBox, browser *fakeBrowser)
		want error
	}{
		{"idle", func(m *Manager, _ *fakeBox, _ *fakeBrowser) {
			m.limits.idle = time.Millisecond
		}, ErrIdle},
		{"expired", func(m *Manager, _ *fakeBox, _ *fakeBrowser) {
			m.limits.life = 50 * time.Millisecond
		}, ErrExpired},
		{"no sandbox", func(_ *Manager, b *fakeBox, _ *fakeBrowser) {
			b.startErr = failed
		}, failed},
		{"left while it starts", func(_ *Manager, b *fakeBox,
			browser *fakeBrowser) {
			b.onStart = func() { browser.Close(nil) }
		}, ErrLeft},
		{"stopping", func(m *Manager, b *fakeBox, _ *fakeBrowser) {
			b.onStart = func() { m.cancel(ErrStopping) }
		}, ErrStopping},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			box, browser := newFakeBox(), newFakeBrowser()
			m := NewManager(box, dialer{})
			tt.give(m, box, browser)

			assertEnds(t, m, box, start(t, m, browser), tt.want)
		})
	}
}
