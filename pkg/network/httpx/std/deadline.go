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
type deadlineBody struct {
	body    io.ReadCloser
	rc      *http.ResponseController
	timeout time.Duration
	// off is set once the deadline cannot be set, or was cleared.
	off bool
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
	if !b.off {
		deadline := time.Now().Add(b.timeout)
		b.off = b.rc.SetReadDeadline(deadline) != nil
	}

	n, err := b.body.Read(p)
	if errors.Is(err, io.EOF) {
		b.clear()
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
