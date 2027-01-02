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

package quichttpx

import (
	"context"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const (
	// _maxHeaderBytes bounds the headers of an HTTP/3 request: the server
	// makes the buffer of a request from the length it announces.
	_maxHeaderBytes = 64 << 10
	// _drainLinger how long a connection is kept once its last request is
	// answered, for the client to get the end of the response.
	_drainLinger = time.Second
)

// h3Conns serves the connections of an http3.Server in its place, to give
// the headers of each request a time limit: http3.Server has none, and
// takes the streams of a connection itself.
type h3Conns struct {
	srv *http3.Server
	// headerTimeout bounds the read of the headers of a request.
	headerTimeout time.Duration

	// draining ends once shutdown starts, killed once what is left is cut.
	draining, killed context.Context
	drain, kill      context.CancelFunc

	// mu guards the calls of conns.Go against draining.
	mu    sync.Mutex
	conns sync.WaitGroup
}

func newH3Conns(srv *http3.Server, headerTimeout time.Duration) *h3Conns {
	c := &h3Conns{srv: srv, headerTimeout: headerTimeout}
	c.killed, c.kill = context.WithCancel(context.Background())
	c.draining, c.drain = context.WithCancel(c.killed)

	return c
}

// h3Listener the listener http3.Server accepts from: conns serves its
// connections, Accept only returns its end.
type h3Listener struct {
	http3.QUICListener
	conns *h3Conns
}

// Accept implements http3.QUICListener.
func (l h3Listener) Accept(ctx context.Context) (*quic.Conn, error) {
	for {
		conn, err := l.QUICListener.Accept(ctx)
		if err != nil {
			return nil, err
		}

		l.conns.start(conn)
	}
}

// start serves conn until it is closed, or shutdown.
func (c *h3Conns) start(conn *quic.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.draining.Err() != nil {
		closeConn(conn)
		return
	}

	c.conns.Go(func() { c.serve(conn) })
}

// shutdown lets the requests in flight finish until ctx ends, then cuts the
// ones left, and returns the error of ctx.
func (c *h3Conns) shutdown(ctx context.Context) error {
	c.mu.Lock()
	c.drain()
	c.mu.Unlock()

	defer c.kill()
	stop := context.AfterFunc(ctx, c.kill)
	c.conns.Wait()

	if !stop() {
		return ctx.Err()
	}

	return nil
}

// close cuts every connection.
func (c *h3Conns) close() {
	c.kill()

	// waits for a start that did not see it
	c.mu.Lock()
	defer c.mu.Unlock()

	c.conns.Wait()
}

func (c *h3Conns) serve(conn *quic.Conn) {
	// closed by drainConn, or by the client already
	defer closeConn(conn)

	h3, err := c.srv.NewRawServerConn(conn)
	if err != nil {
		return
	}

	var control, requests sync.WaitGroup
	control.Go(func() { acceptControl(conn, h3, &control) })

	for {
		str, err := conn.AcceptStream(c.draining)
		if err != nil {
			break
		}

		// moved on by the reads of the body, and cleared at its end
		_ = str.SetReadDeadline(time.Now().Add(c.headerTimeout))
		requests.Go(func() { h3.HandleRequestStream(str) })
	}

	c.drainConn(conn, &requests)
	requests.Wait()
	control.Wait()
}

// acceptControl serves the unidirectional streams of conn, its control one,
// until it is closed.
func acceptControl(conn *quic.Conn, h3 *http3.RawServerConn,
	streams *sync.WaitGroup) {
	for {
		str, err := conn.AcceptUniStream(context.Background())
		if err != nil {
			return
		}

		streams.Go(func() { h3.HandleUnidirectionalStream(str) })
	}
}

// drainConn waits for the requests of conn, refusing the new ones, which the
// client may send again elsewhere, and closes it.
func (c *h3Conns) drainConn(conn *quic.Conn, requests *sync.WaitGroup) {
	ctx, cancel := context.WithCancel(c.killed)
	defer cancel()

	var answered sync.WaitGroup
	answered.Go(func() {
		defer cancel()
		requests.Wait()

		select {
		case <-time.After(_drainLinger):
		case <-conn.Context().Done():
		case <-ctx.Done():
		}
	})

	const refused = quic.StreamErrorCode(http3.ErrCodeRequestRejected)
	for {
		str, err := conn.AcceptStream(ctx)
		if err != nil {
			break
		}

		str.CancelRead(refused)
		str.CancelWrite(refused)
	}

	closeConn(conn)
	answered.Wait()
}

func closeConn(conn *quic.Conn) {
	_ = conn.CloseWithError(
		quic.ApplicationErrorCode(http3.ErrCodeNoError), "")
}
