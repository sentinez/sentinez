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

package stdhttpx

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// deadlineBody is a request body whose every read must make progress
// within timeout: the read deadline of the request is moved on before each
// read, and cleared once the body is done, so that it does not outlive
// the body (HTTP/2 and HTTP/3 keep a timer per stream; HTTP/1 clears it
// itself at EOF).
//
// The body ends with its first error: an HTTP/3 stream gives the bytes that
// come after a timeout once the deadline moves, so the upstream would get
// what the rules, which judged the bytes before it, never saw.
type deadlineBody struct {
	body    io.ReadCloser
	rc      *http.ResponseController
	timeout time.Duration
	// off is set once the deadline cannot be set, or was cleared.
	off bool
	// err the error that ended the body, other than EOF.
	err error
}

// withBodyDeadline wraps the body of req in a deadlineBody, unless it has
// none.
func withBodyDeadline(resp http.ResponseWriter, req *http.Request,
	timeout time.Duration) {
	if req.Body == nil || req.Body == http.NoBody {
		return
	}

	req.Body = &deadlineBody{
		body:    req.Body,
		rc:      http.NewResponseController(resp),
		timeout: timeout,
	}
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}

	if !b.off {
		deadline := time.Now().Add(b.timeout)
		b.off = b.rc.SetReadDeadline(deadline) != nil
	}

	n, err := b.body.Read(p)
	switch {
	case err == nil:
	case errors.Is(err, io.EOF):
		b.clear()
	default:
		// the deadline stays: closing an HTTP/1 body reads the rest of it
		b.err, b.off = err, true
	}

	return n, err
}

func (b *deadlineBody) Close() error {
	b.clear()
	return b.body.Close()
}

func (b *deadlineBody) clear() {
	if b.off {
		return
	}

	b.off = true
	_ = b.rc.SetReadDeadline(time.Time{})
}
