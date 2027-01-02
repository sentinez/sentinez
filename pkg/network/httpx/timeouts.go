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

package httpx

import (
	"net/http"
	"time"
)

// The timeouts of the net/http servers of the edge (std and quic engines,
// both schemes). There is no whole-request ReadTimeout or WriteTimeout: a
// proxy streams uploads, downloads and SSE for as long as they last.
const (
	// ReadHeaderTimeout bounds the read of the request headers
	// (Slowloris).
	ReadHeaderTimeout = 10 * time.Second
	// IdleTimeout bounds the wait for the next request of a keep-alive
	// connection.
	IdleTimeout = 120 * time.Second
	// BodyReadTimeout bounds the wait for the next bytes of a request
	// body: the deadline moves on with each read, so an upload that keeps
	// sending is never cut, a stalled one is.
	BodyReadTimeout = 30 * time.Second
	// ResponseWriteTimeout bounds each write of a response, of 32 KB at
	// most, not the response: a stream or a long download lasts as long as
	// the client reads it, one that stops reading does not hold its
	// connection to the upstream.
	ResponseWriteTimeout = 30 * time.Second
)

// HTTP2Config the HTTP/2 settings of the net/http servers of the edge: a
// connection whose client reads nothing at all is closed. The deadline of a
// write only resets its stream, a frame such a connection never sends.
func HTTP2Config() *http.HTTP2Config {
	return &http.HTTP2Config{WriteByteTimeout: ResponseWriteTimeout}
}
