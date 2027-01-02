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

package netstd

import (
	"bytes"
	"errors"
	"io"
	"net"

	"github.com/cloudwego/gopkg/bufiox"
	"github.com/cloudwego/hertz/pkg/network"
)

// _maxInterim the most bytes of heads read before the final response.
const _maxInterim = 64 << 10

var (
	_ network.Conn               = (*upstreamConn)(nil)
	_ network.ConnTLSer          = (*upstreamConn)(nil)
	_ network.ErrorNormalization = (*upstreamConn)(nil)

	errInterim  = errors.New("std: too many interim responses")
	errSwitched = errors.New("std: upstream switched protocols unasked")
	errBodyRest = errors.New("std: the rest of the body is streamed")

	_contentLength    = []byte("content-length")
	_transferEncoding = []byte("transfer-encoding")
)

// upstreamConn a client conn that hides from the client of Hertz what it
// gets wrong in a response:
//   - It takes a 1xx other than 100 as the final response, and gives the
//     conn back while the final one is still to come: the next request on it
//     would get the response of this one. They are skipped.
//   - It reads the start of a body to stream whole when only the end of the
//     conn ends it. That read is cut at what came already.
type upstreamConn struct {
	TLSConn

	// sent whether a request was sent whose response was not read yet.
	sent bool
	// unframed the bytes left of the head of a response whose body ends
	// with the conn, 0 when none is read.
	unframed int
	// prefetch whether that body is read next.
	prefetch bool
}

// newUpstreamConn the client conn over c, a *tls.Conn for a TLS one.
func newUpstreamConn(c net.Conn) *upstreamConn {
	return &upstreamConn{TLSConn: TLSConn{Conn: Conn{
		c:  c,
		br: bufiox.NewDefaultReaderSize(c, 0),
		bw: bufiox.NewDefaultWriter(c),
	}}}
}

// Flush implements network.Writer. The client calls it last of a request.
func (c *upstreamConn) Flush() error {
	c.sent, c.unframed, c.prefetch = true, 0, false

	return c.TLSConn.Flush()
}

// Peek implements network.Reader. The first one after a request starts at
// its final response.
func (c *upstreamConn) Peek(n int) ([]byte, error) {
	if c.sent {
		c.sent = false
		if err := c.readHead(); err != nil {
			return nil, err
		}
	}

	if c.prefetch && c.Len() == 0 {
		c.prefetch = false
		return nil, errBodyRest
	}

	return c.TLSConn.Peek(n)
}

// Skip implements network.Reader.
func (c *upstreamConn) Skip(n int) error {
	if c.unframed > 0 {
		c.unframed = max(c.unframed-n, 0)
		c.prefetch = c.unframed == 0
	}

	return c.TLSConn.Skip(n)
}

// readHead skips the interim responses, up to the head of the final one. An
// error before the first byte is the one of the conn, for the client to try
// another one; a head cut short is left to the client to refuse.
func (c *upstreamConn) readHead() error {
	for skipped := 0; ; {
		if _, err := c.TLSConn.Peek(1); err != nil {
			if skipped > 0 && err == io.EOF {
				return io.ErrUnexpectedEOF
			}

			return err
		}

		head := c.peekHead()

		switch status := statusOf(head); {
		case string(status) == "101":
			// no request of this conn asks for it
			return errSwitched
		case len(status) != 3 || status[0] != '1':
			if len(head) > 0 && !framed(head) {
				c.unframed = len(head)
			}

			return nil
		}

		skipped += len(head)
		if skipped > _maxInterim {
			return errInterim
		}

		if err := c.TLSConn.Skip(len(head)); err != nil {
			return err
		}
	}
}

// peekHead the head of the next response, its blank line included; nil when
// it is cut short, or longer than _maxInterim.
func (c *upstreamConn) peekHead() []byte {
	for seen := 0; ; {
		b, err := c.TLSConn.Peek(max(c.Len(), seen+1))
		if err != nil {
			return nil
		}

		// the blank line may have started in what was seen
		if end := headEnd(b, max(seen-2, 0)); end > 0 {
			return b[:end]
		}

		if seen = len(b); seen > _maxInterim {
			return nil
		}
	}
}

// headEnd the length of the head b starts with, its blank line searched from
// from on; 0 when b has no blank line.
func headEnd(b []byte, from int) int {
	for {
		i := bytes.IndexByte(b[from:], '\n')
		if i < 0 {
			return 0
		}

		from += i + 1
		switch rest := b[from:]; {
		case bytes.HasPrefix(rest, []byte("\n")):
			return from + 1
		case bytes.HasPrefix(rest, []byte("\r\n")):
			return from + 2
		}
	}
}

// statusOf the status code of the response head, empty when it has none.
func statusOf(head []byte) []byte {
	line, _, _ := bytes.Cut(head, []byte("\n"))
	_, rest, _ := bytes.Cut(line, []byte(" "))
	status, _, _ := bytes.Cut(bytes.TrimSpace(rest), []byte(" "))

	return status
}

// framed reports whether head tells where its body ends.
func framed(head []byte) bool {
	for line := range bytes.Lines(head) {
		name, _, _ := bytes.Cut(line, []byte(":"))
		if bytes.EqualFold(name, _contentLength) ||
			bytes.EqualFold(name, _transferEncoding) {
			return true
		}
	}

	return false
}
