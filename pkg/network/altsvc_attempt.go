// Copyright 2026 Sentinéz Labs.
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

package network

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"

	"github.com/quic-go/quic-go/http3"
)

// The headers by which a client tells that a request may be sent twice, as
// net/http reads them.
const (
	_idempotencyKey  = "Idempotency-Key"
	_xIdempotencyKey = "X-Idempotency-Key"
)

// h3Attempt a request sent over HTTP/3, and what tells whether it can be
// sent again over TCP when that fails.
type h3Attempt struct {
	// req the request to send.
	req *http.Request
	// body the one of req, nil without one.
	body *trackedBody
	// repeatable whether handling the request twice does no harm.
	repeatable bool
	// sent whether the headers left, so that the upstream may have handled
	// the request; only known when it is not repeatable.
	sent atomic.Bool
}

func newH3Attempt(req *http.Request) *h3Attempt {
	a := &h3Attempt{req: req, repeatable: isRepeatable(req)}

	ctx := req.Context()
	if !a.repeatable {
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			WroteHeaders: func() { a.sent.Store(true) },
		})
	}

	if req.Body != nil && req.Body != http.NoBody {
		a.body = &trackedBody{body: req.Body}
	}

	if !a.repeatable || a.body != nil {
		a.req = req.WithContext(ctx)
	}

	if a.body != nil {
		a.req.Body = a.body
	}

	return a
}

// isRepeatable reports whether req may be sent twice, by the rule of
// net/http: a method without side effects, or an idempotency key.
func isRepeatable(req *http.Request) bool {
	switch req.Method {
	case "", http.MethodGet, http.MethodHead,
		http.MethodOptions, http.MethodTrace:
		return true
	}

	return req.Header.Get(_idempotencyKey) != "" ||
		req.Header.Get(_xIdempotencyKey) != ""
}

// aborted reports whether the client ended the request: it went away, or
// its body failed.
func (a *h3Attempt) aborted() bool {
	return a.req.Context().Err() != nil ||
		a.body != nil && a.body.failed()
}

// replay returns req to be sent again, or cause, the error of the attempt,
// when the upstream may have handled it or its body cannot be read again.
// A body HTTP/3 never read is sent as is: an HTTP/3 server gives a GET an
// open body of unknown length (-1), which httputil.ReverseProxy forwards.
func (a *h3Attempt) replay(req *http.Request, cause error,
) (*http.Request, error) {
	if !a.repeatable && a.sent.Load() && !isRejected(cause) {
		return nil, cause
	}

	if a.body == nil || a.body.stop() {
		return req, nil
	}

	if req.GetBody == nil {
		return nil, cause
	}

	body, err := req.GetBody()
	if err != nil {
		return nil, cause
	}

	req = req.Clone(req.Context())
	req.Body = body

	return req, nil
}

// isRejected reports whether err is the upstream refusing a request
// without handling any of it (RFC 9114 section 4.1.1).
func isRejected(err error) bool {
	var h3Err *http3.Error

	return errors.As(err, &h3Err) &&
		h3Err.ErrorCode == http3.ErrCodeRequestRejected
}

// trackedBody records whether a body was read, and leaves closing it to
// the caller of RoundTrip, so an unread body can still be sent over TCP.
type trackedBody struct {
	body io.Reader

	mu sync.Mutex
	// reading whether a Read runs: http3 reads from its own goroutine.
	reading bool
	read    bool
	stopped bool
	err     error
}

func (b *trackedBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()

		return 0, http.ErrBodyReadAfterClose
	}
	b.reading = true
	b.mu.Unlock()

	n, err := b.body.Read(p)

	b.mu.Lock()
	defer b.mu.Unlock()

	b.reading = false
	b.read = b.read || n > 0
	if err != nil && !errors.Is(err, io.EOF) {
		b.err = err
	}

	return n, err
}

func (*trackedBody) Close() error { return nil }

// stop ends the reads, and reports whether the body is still whole.
func (b *trackedBody) stop() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.stopped = true

	return !b.read && !b.reading
}

// failed reports whether reading the body failed.
func (b *trackedBody) failed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.err != nil
}
