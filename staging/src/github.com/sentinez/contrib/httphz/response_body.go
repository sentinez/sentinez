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

package httphz

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/network"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/hertz-contrib/http2"
	"github.com/sentinez/core/szhttp"
)

var _ szhttp.StreamedResponse = (*Context)(nil)

const (
	// _maxCapturedBody the most bytes of a streamed response body
	// ResponseBody keeps, as the other engines (httpx).
	_maxCapturedBody = 4 << 20
	// _h2Chunk the most bytes of a response read at once for an HTTP/2
	// client: what its writer buffers.
	_h2Chunk = 4 << 10
	// _lengthUntilClose the content length of hertz for a body only the
	// end of the conn ends.
	_lengthUntilClose = -2
)

// capturedBody a streamed response body too large for ResponseBody: what was
// read of it, then its rest.
type capturedBody struct {
	io.Reader
	rest io.Reader
}

// Close implements io.Closer.
func (b *capturedBody) Close() error {
	return closeBody(b.rest)
}

// OnEnd calls fn once the rest of the body ended.
func (b *capturedBody) OnEnd(fn func(read int64)) bool {
	return onEnd(b.rest, fn)
}

func closeBody(body io.Reader) error {
	if c, ok := body.(io.Closer); ok {
		return c.Close()
	}

	return nil
}

func onEnd(body io.Reader, fn func(read int64)) bool {
	b, ok := body.(interface {
		OnEnd(fn func(read int64)) bool
	})

	return ok && b.OnEnd(fn)
}

// ResponseBody implements szhttp.Context. It reads a body streamed from the
// upstream up to _maxCapturedBody: a larger one is nil, and still streamed.
// One the upstream cut short is nil too, and the response a 502.
func (c *Context) ResponseBody() []byte {
	resp := &c.req.Response
	if !resp.IsBodyStream() {
		return resp.Body()
	}

	stream := resp.BodyStream()
	if _, ok := stream.(*capturedBody); ok ||
		resp.Header.ContentLength() > _maxCapturedBody {
		return nil
	}

	var buf bytes.Buffer
	_, err := buf.ReadFrom(io.LimitReader(stream, _maxCapturedBody+1))
	if err != nil {
		resp.Reset()
		resp.SetStatusCode(http.StatusBadGateway)

		return nil
	}

	if buf.Len() > _maxCapturedBody {
		resp.ConstructBodyStream(resp.BodyBuffer(), &capturedBody{
			Reader: io.MultiReader(&buf, stream), rest: stream,
		})

		return nil
	}

	resp.SetBodyRaw(buf.Bytes())
	resp.Header.SetContentLength(buf.Len())

	return resp.Body()
}

// OnResponseEnd implements szhttp.StreamedResponse.
func (c *Context) OnResponseEnd(fn func(sent int64)) bool {
	resp := &c.req.Response

	return resp.IsBodyStream() && onEnd(resp.BodyStream(), fn)
}

// streamResponse prepares the streamed body of the response of rc, if it has
// one, for the protocol of its client. The server sends it next.
func streamResponse(rc *app.RequestContext) {
	resp := &rc.Response
	if !resp.IsBodyStream() {
		return
	}

	body, conn := resp.BodyStream(), rc.GetConn()
	if w, err := http2.NewResponseWriter(conn); err == nil {
		resp.ConstructBodyStream(resp.BodyBuffer(),
			&h2Body{Reader: body, w: w})

		return
	}

	if resp.Header.ContentLength() >= 0 || conn == nil {
		return
	}

	if !rc.Request.Header.IsHTTP11() {
		resp.Header.SetContentLength(_lengthUntilClose)
		resp.Header.Del("Transfer-Encoding") // the one it sets, identity
		resp.HijackWriter(&untilCloseWriter{resp: resp, conn: conn})

		return
	}

	// the head does not wait for the first bytes of the body
	resp.ImmediateHeaderFlush = true
	resp.ConstructBodyStream(resp.BodyBuffer(),
		&chunkedBody{Reader: body, conn: conn})
}

// chunkedBody a body sent in chunks over HTTP/1.1. Hertz ends one it fails to
// read as a whole one: its conn is closed first, so the client knows.
type chunkedBody struct {
	io.Reader
	conn network.Conn
}

// Read implements io.Reader.
func (b *chunkedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		_ = b.conn.Close()
	}

	return n, err
}

// Close implements io.Closer.
func (b *chunkedBody) Close() error {
	return closeBody(b.Reader)
}

// h2Body a body sent over HTTP/2. The server only sends what it read once
// its buffer is full, and never closes the body of a stream the client
// reset: Read sends what came before it waits for more, and closes the body
// once that fails.
type h2Body struct {
	io.Reader
	w network.ExtWriter
}

// Read implements io.Reader.
func (b *h2Body) Read(p []byte) (int, error) {
	_ = b.w.Flush()

	// Flush does not return its error, the next write does
	if _, err := b.w.Write(nil); err != nil {
		_ = b.Close()
		return 0, err
	}

	return b.Reader.Read(p[:min(len(p), _h2Chunk)])
}

// Close implements io.Closer.
func (b *h2Body) Close() error {
	return closeBody(b.Reader)
}

// untilCloseWriter sends a body of unknown length to an HTTP/1.0 client,
// which knows no chunks: the end of the conn ends it.
type untilCloseWriter struct {
	resp *protocol.Response
	conn network.Conn
}

// Write implements io.Writer.
func (w *untilCloseWriter) Write(p []byte) (int, error) {
	return w.conn.Write(p)
}

// Flush implements network.ExtWriter.
func (w *untilCloseWriter) Flush() error {
	return w.conn.Flush()
}

// Finalize implements network.ExtWriter: it sends the response.
func (w *untilCloseWriter) Finalize() error {
	defer func() { _ = w.resp.CloseBodyStream() }()

	if _, err := w.conn.Write(w.resp.Header.Header()); err != nil {
		return err
	}

	_, err := io.Copy(w, struct{ io.Reader }{w.resp.BodyStream()})

	return err
}
