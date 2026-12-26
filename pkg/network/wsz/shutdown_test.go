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

package wsz

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _testTimeout = 5 * time.Second

// freeAddr an address of the loopback nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, l.Close())

	return l.Addr().String()
}

// startServer serves a socket that adds its clients to m, and returns its
// address and what ListenAndServe returns.
func startServer(t *testing.T, m *Manager) (*WebSocket, string, chan error) {
	t.Helper()
	ws := NewServer(&settingpb.Config{})
	require.NoError(t, ws.HandlerFunc("/ws", func(c szhttp.Context) error {
		conn, err := c.Unwrap().(*httpx.Context).Upgrade(nil)
		if err != nil {
			return err
		}

		client := m.AddClient("test", conn)
		defer m.RemoveClient(client)
		_, _, err = conn.ReadMessage()

		return err
	}))

	addr, done := freeAddr(t), make(chan error, 1)
	go func() { done <- ws.ListenAndServe(addr) }()

	return ws, addr, done
}

func dialServer(t *testing.T, addr string) *websocket.Conn {
	t.Helper()

	var conn *websocket.Conn
	require.Eventually(t, func() bool {
		var err error
		conn, _, err = websocket.DefaultDialer.Dial("ws://"+addr+"/ws", nil)

		return err == nil
	}, _testTimeout, 10*time.Millisecond)
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func (m *Manager) size() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.clients)
}

func assertGoingAway(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(_testTimeout)))
	_, _, err := conn.ReadMessage()
	assert.True(t, websocket.IsCloseError(err, websocket.CloseGoingAway),
		"got %v", err)
}

func TestShutdown(t *testing.T) {
	m := NewManager()
	ws, addr, done := startServer(t, m)
	first, second := dialServer(t, addr), dialServer(t, addr)
	require.Eventually(t, func() bool { return m.size() == 2 },
		_testTimeout, time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), _testTimeout)
	defer cancel()
	require.NoError(t, ws.Shutdown(ctx))
	require.NoError(t, m.Shutdown(ctx))

	assert.ErrorIs(t, <-done, http.ErrServerClosed)
	assertGoingAway(t, first)
	assertGoingAway(t, second)
	assert.Eventually(t, func() bool { return m.size() == 0 },
		_testTimeout, time.Millisecond)

	_, err := net.DialTimeout("tcp", addr, time.Second)
	assert.Error(t, err, "still listening")
}

// TestManager_AddAfterShutdown a socket upgraded while the server stops is
// closed as the others.
func TestManager_AddAfterShutdown(t *testing.T) {
	m := NewManager()
	ws, addr, _ := startServer(t, m)
	t.Cleanup(func() { _ = ws.Shutdown(context.Background()) })
	require.NoError(t, m.Shutdown(t.Context()))

	assertGoingAway(t, dialServer(t, addr))
}
