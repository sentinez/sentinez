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

package proxyhz

import (
	"errors"
	"io"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	hzws "github.com/hertz-contrib/websocket"
)

// _closeWait how long writing the close message of a peer may take.
const _closeWait = time.Second

// wsConn a websocket, of the client (hzws.Conn) or of the upstream
// (websocket.Conn): one reader and one writer at a time.
type wsConn interface {
	NextReader() (messageType int, r io.Reader, err error)
	NextWriter(messageType int) (io.WriteCloser, error)
	WriteControl(messageType int, data []byte, deadline time.Time) error
	Close() error
}

var (
	_ wsConn = (*hzws.Conn)(nil)
	_ wsConn = (*websocket.Conn)(nil)
)

// relay sends the messages of each of client and upstream to the other,
// until one of them leaves, and closes both.
func relay(client, upstream wsConn) {
	var wg sync.WaitGroup

	// closing both unblocks the reader of the other direction
	pipe := func(dst, src wsConn) {
		defer func() {
			_ = dst.Close()
			_ = src.Close()
		}()

		err := copyMessages(dst, src)
		_ = dst.WriteControl(websocket.CloseMessage, closeMessage(err),
			time.Now().Add(_closeWait))
	}

	wg.Go(func() { pipe(client, upstream) })
	pipe(upstream, client)
	wg.Wait()
}

// copyMessages streams the messages of src to dst, until one fails.
func copyMessages(dst, src wsConn) error {
	for {
		messageType, r, err := src.NextReader()
		if err != nil {
			return err
		}

		w, err := dst.NextWriter(messageType)
		if err != nil {
			return err
		}

		if _, err := io.Copy(w, r); err != nil {
			return err
		}

		if err := w.Close(); err != nil {
			return err
		}
	}
}

// closeMessage the payload of the close message telling a peer why the
// other one, whose reader failed with err, left: its own close code, else
// going away.
func closeMessage(err error) []byte {
	code, text := websocket.CloseGoingAway, ""

	var closed *websocket.CloseError
	var closedClient *hzws.CloseError
	switch {
	case errors.As(err, &closed):
		code, text = closed.Code, closed.Text
	case errors.As(err, &closedClient):
		code, text = closedClient.Code, closedClient.Text
	}

	// a peer gone without a close message; the code is never sent
	if code == websocket.CloseAbnormalClosure {
		code, text = websocket.CloseGoingAway, ""
	}

	return websocket.FormatCloseMessage(code, text)
}
