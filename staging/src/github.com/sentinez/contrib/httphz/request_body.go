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

package httphz

import (
	"bytes"
	"io"

	"github.com/cloudwego/hertz/pkg/protocol"
	netstd "github.com/sentinez/contrib/httphz/net/std"
	"github.com/sentinez/core/szhttp"
)

// _maxBodyPrealloc how much of the buffer of a body its Content-Length,
// which the client chooses, reserves before its bytes come.
const _maxBodyPrealloc = 64 << 10

// requestBody the body of a request, streamed by the server.
type requestBody struct {
	// head the bytes Body returns, once it read them.
	head []byte
	read bool
	// replay the stream the request has since, nil when it had none.
	replay *replayBody
}

// load returns the first limit bytes of the body of req, read once. The
// stream of req gives them again before the rest.
func (b *requestBody) load(req *protocol.Request, limit int64) []byte {
	if b.read {
		return b.head
	}
	b.read = true

	if !req.IsBodyStream() {
		body := req.Body()
		b.head = body[:min(int64(len(body)), limit)]

		return b.head
	}

	var buf bytes.Buffer
	if n := int64(req.Header.ContentLength()); n > 0 {
		// MinRead more: ReadFrom grows the buffer to read the EOF
		buf.Grow(int(min(n, limit, _maxBodyPrealloc)) + bytes.MinRead)
	}

	// A body cut short gives the bytes that came: the rules still see
	// them, the upstream gets the same error after them.
	b.replay = &replayBody{rest: req.BodyStream()}
	_, _ = buf.ReadFrom(io.LimitReader(restReader{b.replay}, limit))

	b.head = buf.Bytes()
	b.replay.head.Reset(b.head)
	req.ConstructBodyStream(req.BodyBuffer(), b.replay)

	return b.head
}

// cut reports whether bytes of the body are left on the conn of the
// request, once load took over its stream: the server no longer skips
// them.
func (b *requestBody) cut() bool {
	return b.replay != nil && !b.replay.eof
}

// replayBody gives the bytes read from a stream again, then the rest.
type replayBody struct {
	head bytes.Reader
	rest io.Reader
	// eof whether rest was read to its end.
	eof bool
}

func (r *replayBody) Read(p []byte) (int, error) {
	if r.head.Len() > 0 {
		return r.head.Read(p)
	}

	return restReader{r}.Read(p)
}

// Close closes the stream, if it can be.
func (r *replayBody) Close() error {
	if c, ok := r.rest.(io.Closer); ok {
		return c.Close()
	}

	return nil
}

// restReader reads the rest of a replayBody, noting its end.
type restReader struct {
	*replayBody
}

func (r restReader) Read(p []byte) (int, error) {
	n, err := r.rest.Read(p)
	r.eof = r.eof || err == io.EOF

	return n, err
}

// Body implements szhttp.Context: the first BodyLimit bytes of the request
// body (the default of the WAF when 0), read once per request. The request
// body then gives them again before the rest, so the upstream gets it
// whole.
func (c *Context) Body() []byte {
	limit := c.BodyLimit()
	if limit == 0 {
		limit = szhttp.DefaultBodyLimitBytes
	}

	return c.body.load(&c.req.Request, limit)
}

// closeCutBody closes the conn after the response when bytes of the body
// are left on it, which would be read as the next request. HTTP/2 frames
// the bodies: nothing is left on its conn.
func (c *Context) closeCutBody() {
	if !c.body.cut() {
		return
	}

	switch c.req.GetConn().(type) {
	case *netstd.Conn, *netstd.TLSConn:
		c.req.SetConnectionClose()
	}
}
