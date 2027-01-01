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

package shell

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/sentinez/pkg/apps/shell/session"
)

const (
	// _maxMessageBytes the largest message of a browser, e.g. a paste,
	// which the console cuts.
	_maxMessageBytes = 64 << 10
	// _ticketTimeout how long a browser has to give its ticket.
	_ticketTimeout = 5 * time.Second
	_writeTimeout  = 10 * time.Second
	_pingEvery     = 30 * time.Second
	// _silence how long a browser may be silent: two pings lost.
	_silence = 75 * time.Second
)

// The types of the JSON messages; what is typed and printed goes in binary
// ones.
const (
	_typeAuth   = "auth"
	_typeResize = "resize"
	_typeReady  = "ready"
	_typeExit   = "exit"
)

// The reasons of an exit message.
const (
	_reasonExited   = "exited"
	_reasonIdle     = "idle"
	_reasonExpired  = "expired"
	_reasonStopping = "stopping"
	_reasonTicket   = "ticket"
	_reasonFailed   = "failed"
)

var errMessage = errors.New("unexpected message")

// message a JSON message, from or to the browser.
type message struct {
	Type   string `json:"type"`
	Ticket string `json:"ticket,omitempty"`
	Cols   uint16 `json:"cols,omitempty"`
	Rows   uint16 `json:"rows,omitempty"`
	Reason string `json:"reason,omitempty"`
}

var _ session.Browser = (*browser)(nil)

// browser the WebSocket of a browser.
type browser struct {
	conn *websocket.Conn
	// mu one write at a time
	mu sync.Mutex

	once sync.Once
	stop chan struct{}
	wg   sync.WaitGroup
}

func newBrowser(conn *websocket.Conn) *browser {
	conn.SetReadLimit(_maxMessageBytes)

	return &browser{conn: conn, stop: make(chan struct{})}
}

// ticket reads the first message, which holds the ticket, then keeps the
// connection alive until Close.
func (b *browser) ticket() (string, error) {
	err := b.conn.SetReadDeadline(time.Now().Add(_ticketTimeout))
	if err != nil {
		return "", err
	}

	m, _, err := b.read()
	if err != nil {
		return "", err
	}

	if m.Type != _typeAuth || m.Ticket == "" {
		return "", errMessage
	}

	b.conn.SetPongHandler(func(string) error { return b.heard() })
	b.wg.Go(b.ping)

	return m.Ticket, b.heard()
}

func (b *browser) heard() error {
	return b.conn.SetReadDeadline(time.Now().Add(_silence))
}

func (b *browser) ping() {
	ticker := time.NewTicker(_pingEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// a failure shows in the next read
			_ = b.conn.WriteControl(websocket.PingMessage, nil,
				time.Now().Add(_writeTimeout))
		case <-b.stop:
			return
		}
	}
}

// read the next message: a JSON one, else the bytes typed.
func (b *browser) read() (message, []byte, error) {
	kind, data, err := b.conn.ReadMessage()
	if err != nil {
		return message{}, nil, err
	}

	if kind == websocket.BinaryMessage {
		return message{}, data, nil
	}

	var m message
	err = json.Unmarshal(data, &m)

	return m, nil, err
}

// Ready implements [session.Browser].
func (b *browser) Ready() error {
	return b.send(message{Type: _typeReady})
}

// Receive implements [session.Browser].
func (b *browser) Receive() (session.Event, error) {
	for {
		m, typed, err := b.read()
		if err != nil {
			return session.Event{}, err
		}

		if err := b.heard(); err != nil {
			return session.Event{}, err
		}

		switch {
		case len(typed) > 0:
			return session.Event{Input: typed}, nil
		case m.Type == _typeResize && m.Cols > 0 && m.Rows > 0:
			return session.Event{Cols: m.Cols, Rows: m.Rows}, nil
		}
	}
}

// Write implements [session.Browser].
func (b *browser) Write(p []byte) (int, error) {
	if err := b.write(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}

	return len(p), nil
}

func (b *browser) send(m message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}

	return b.write(websocket.TextMessage, data)
}

func (b *browser) write(kind int, data []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	err := b.conn.SetWriteDeadline(time.Now().Add(_writeTimeout))
	if err != nil {
		return err
	}

	return b.conn.WriteMessage(kind, data)
}

// Close implements [session.Browser].
func (b *browser) Close(reason error) {
	b.once.Do(func() {
		// the browser may have left
		_ = b.send(message{Type: _typeExit, Reason: reasonOf(reason)})
		_ = b.conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(_writeTimeout))
		close(b.stop)
		_ = b.conn.Close()
		b.wg.Wait()
	})
}

// reasonOf what the console is told of err; the logs hold the rest.
func reasonOf(err error) string {
	switch {
	case err == nil:
		return _reasonExited
	case errors.Is(err, session.ErrIdle):
		return _reasonIdle
	case errors.Is(err, session.ErrExpired):
		return _reasonExpired
	case errors.Is(err, session.ErrStopping):
		return _reasonStopping
	case errors.Is(err, session.ErrTicket):
		return _reasonTicket
	default:
		return _reasonFailed
	}
}
