// Copyright 2025 Duc-Hung Ho.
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
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/pkg/szlog"
)

const (
	// _maxMessageBytes the largest message a client may send: each one is
	// held until every client has it.
	_maxMessageBytes = 64 << 10
	// _queuedMessages the messages waiting for one client: enough for a
	// burst; a client further behind is cut, so that it neither holds
	// memory nor delays the others.
	_queuedMessages = 64
	// _writeTimeout how long one message may take to reach a client.
	_writeTimeout = 10 * time.Second
)

func NewManager() *Manager {
	return &Manager{clients: make(map[*Client]struct{})}
}

// Manager the connected clients. A client is its connection: the name it
// gives itself is only a label, that several may share.
type Manager struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
}

// Client a connection of a Manager, written by its own goroutine.
type Client struct {
	name  string
	conn  *websocket.Conn
	queue chan []byte
	// stop is closed once the client must be cut, done once its
	// goroutine has returned.
	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}
}

// AddClient adds conn, whose client calls itself name. The caller reads
// conn, writes nothing to it, and gives the client to RemoveClient.
func (m *Manager) AddClient(name string, conn *websocket.Conn) *Client {
	conn.SetReadLimit(_maxMessageBytes)

	c := &Client{
		name:  name,
		conn:  conn,
		queue: make(chan []byte, _queuedMessages),
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
	}

	go c.writeLoop()

	m.mu.Lock()
	m.clients[c] = struct{}{}
	m.mu.Unlock()

	szlog.Debugf("Manager.AddClient : client %s added", name)

	return c
}

// RemoveClient removes c, closes its connection and waits for its
// goroutine. The other clients of the same name stay.
func (m *Manager) RemoveClient(c *Client) {
	m.mu.Lock()
	delete(m.clients, c)
	m.mu.Unlock()

	c.cut()
	// also ends a write in progress
	_ = c.conn.Close()
	<-c.done

	szlog.Debugf("Manager.RemoveClient : client %s removed", c.name)
}

// Broadcast queues message, not to be changed after, for every client. It
// never waits for one.
func (m *Manager) Broadcast(message []byte) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for c := range m.clients {
		select {
		case c.queue <- message:
		default:
			szlog.Warnf("Manager.Broadcast: client %s too slow, cut",
				c.name)
			c.cut()
		}
	}
}

// cut makes the goroutine of c close its connection, which ends the reads
// of the caller of AddClient.
func (c *Client) cut() {
	c.stopOnce.Do(func() { close(c.stop) })
}

// writeLoop the only writer of the connection, until c is cut or a write
// fails.
func (c *Client) writeLoop() {
	defer close(c.done)
	defer func() { _ = c.conn.Close() }()

	for {
		select {
		case <-c.stop:
			return
		case message := <-c.queue:
			if err := c.write(message); err != nil {
				szlog.Warnf("Manager: write to client %s: %v",
					c.name, err)
				return
			}
		}
	}
}

func (c *Client) write(message []byte) error {
	deadline := time.Now().Add(_writeTimeout)
	if err := c.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}

	return c.conn.WriteMessage(websocket.TextMessage, message)
}
