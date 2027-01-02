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

package proxyhz

import (
	"context"
	"errors"
	"io"

	"github.com/cloudwego/hertz/pkg/protocol"
)

// errBodyClosed what Read returns once the body is closed.
var errBodyClosed = errors.New("httpxdmz: read on a closed response body")

// forceCloser a response body of the client of Hertz: ForceClose closes its
// conn, while Close alone first reads the body to its end.
type forceCloser interface {
	io.ReadCloser
	ForceClose() error
}

// upstreamBody a response body streamed from the upstream. Its conn is used
// again once the body was read to its end, else closed: as soon as a read
// fails, the client left, or Close is called.
type upstreamBody struct {
	// body nil once released.
	body forceCloser
	// untilClose whether only the end of the conn ends the body.
	untilClose bool
	// err what Read returns once the body is released.
	err error
	// read the bytes read so far.
	read int64
	// onEnd what the end of the body calls.
	onEnd []func(read int64)

	// stop cancels the close of the conn when the client leaves, and
	// reports false if it started: left is closed once it is done.
	stop func() bool
	left chan struct{}
}

// streamBody makes the body of resp, just read from the upstream, an
// upstreamBody, if it is streamed. ctx ends when the client leaves.
func streamBody(ctx context.Context, resp *protocol.Response) {
	if !resp.IsBodyStream() {
		return
	}

	body, ok := resp.BodyStream().(forceCloser)
	if !ok {
		return
	}

	if resp.Header.ContentLength() == 0 {
		// nobody reads an empty body: its conn is given back now
		_ = body.Close()
		resp.ConstructBodyStream(resp.BodyBuffer(),
			&upstreamBody{err: io.EOF})

		return
	}

	b := &upstreamBody{
		body:       body,
		untilClose: resp.Header.ContentLength() == -2,
		left:       make(chan struct{}),
	}
	b.stop = context.AfterFunc(ctx, func() {
		defer close(b.left)
		_ = body.ForceClose()
	})

	resp.ConstructBodyStream(resp.BodyBuffer(), b)
}

// Read implements io.Reader.
func (b *upstreamBody) Read(p []byte) (int, error) {
	if b.body == nil {
		return 0, b.err
	}

	n, err := b.body.Read(p)
	b.read += int64(n)

	if err != nil {
		b.release(err)
	}

	return n, err
}

// Close implements io.Closer.
func (b *upstreamBody) Close() error {
	b.release(errBodyClosed)

	return nil
}

// OnEnd calls fn with the bytes read of the body once it ended. It reports
// false when it did already.
func (b *upstreamBody) OnEnd(fn func(read int64)) bool {
	if b.body == nil {
		return false
	}

	b.onEnd = append(b.onEnd, fn)

	return true
}

// release gives the conn back if err is io.EOF, the body being read whole,
// else closes it. Only the first call does.
func (b *upstreamBody) release(err error) {
	if b.body == nil {
		return
	}

	// the body is used again once closed: nothing may close it later
	if !b.stop() {
		<-b.left
	}

	if err != io.EOF || b.untilClose {
		_ = b.body.ForceClose()
	}

	_ = b.body.Close()
	b.body, b.err = nil, err

	for _, fn := range b.onEnd {
		fn(b.read)
	}
	b.onEnd = nil
}
