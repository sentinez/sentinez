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
	"bytes"
	"net/http"

	"github.com/sentinez/core/szhttp"
)

var _ http.ResponseWriter = (*responseWriter)(nil)

// outState where the response of an outWriter goes.
type outState int

const (
	// outPass straight to the client.
	outPass outState = iota
	// outHoldHead held, its status and headers not written yet.
	outHoldHead
	// outHoldBody held, its body too (szhttp.HoldBody).
	outHoldBody
	// outDrop dropped (szhttp.HoldDrop).
	outDrop
)

// _maxCapturedBody bounds how much of a proxied response is kept for
// ResponseBody; larger responses are streamed through but not captured.
const _maxCapturedBody = szhttp.MaxCapturedBody

// _maxPooledBodyBuf drops oversized buffers instead of pooling them.
const _maxPooledBodyBuf = 64 << 10

// responseWriter is what the response of a Context is written to, by the
// reverse proxy and by the Context itself: it records the status, keeps
// the body for ResponseBody (CaptureResponse), and holds the response
// (HoldResponse) until a stage releases or drops it.
type responseWriter struct {
	// w the writer of the client.
	w     http.ResponseWriter
	state outState
	// sent is set once a byte of the response went to w.
	sent bool
	// header the headers of the held response; w.Header() when passing.
	header http.Header
	// code the status of the response, as StatusCode gives it: 200 until
	// one is written or held.
	code int
	// status the status held, 0 until one is.
	status int
	decide func(status int) szhttp.Hold
	// onHeader the functions of OnResponseHeader, called once the final
	// status is known, right before it and the headers go to w
	onHeader []func(status int)
	// respBuf the body captured for ResponseBody, or held.
	respBuf bytes.Buffer
	// capture is set by CaptureResponse: respBuf keeps the body.
	capture bool
	// bodyOverflow is set once a captured body exceeds _maxCapturedBody.
	bodyOverflow bool
	// written the body bytes sent to w.
	written int64
}

// Header implements http.ResponseWriter.
func (o *responseWriter) Header() http.Header {
	if o.state == outPass {
		return o.w.Header()
	}

	return o.header
}

// WriteHeader implements http.ResponseWriter. Held, the status and the
// headers wait for the decision of the stage holding them.
func (o *responseWriter) WriteHeader(code int) {
	switch o.state {
	case outPass:
		// a status after the final one is superfluous: w ignores it
		if !o.sent || o.code < http.StatusOK {
			o.code = code
			o.beforeHeader(code)
		}

		o.sent = true
		o.w.WriteHeader(code)
	case outHoldHead:
		o.holdHead(code)
	case outHoldBody, outDrop:
		// written already: superfluous, as for http.ResponseWriter
	}
}

// Write implements http.ResponseWriter.
func (o *responseWriter) Write(b []byte) (int, error) {
	if o.state == outHoldHead {
		o.WriteHeader(http.StatusOK)
	}

	switch o.state {
	case outHoldBody:
		return o.holdBody(b)
	case outDrop:
		return len(b), nil
	}

	if !o.sent {
		// the implicit status of w
		o.beforeHeader(o.code)
	}

	o.captureBody(b)
	o.sent = true

	return o.send(b)
}

// FlushError is what http.ResponseController and Context.Flush call:
// a held response has nothing to flush.
func (o *responseWriter) FlushError() error {
	if o.state != outPass {
		return nil
	}

	switch w := o.w.(type) {
	case interface{ FlushError() error }:
		return w.FlushError()
	case http.Flusher:
		w.Flush()
		return nil
	}

	return http.ErrNotSupported
}

// Unwrap lets http.ResponseController reach Hijack and the deadlines,
// which httputil.ReverseProxy needs for protocol upgrades.
func (o *responseWriter) Unwrap() http.ResponseWriter {
	return o.w
}

// onResponseHeader adds fn to the functions called right before the final
// status and the headers are sent; fn is never called when they were
// already.
func (o *responseWriter) onResponseHeader(fn func(status int)) {
	if o.sent && o.code >= http.StatusOK {
		return
	}

	o.onHeader = append(o.onHeader, fn)
}

// beforeHeader calls the functions of onResponseHeader with the status
// code, once, if it is a final one: they may still change the headers.
func (o *responseWriter) beforeHeader(code int) {
	if code < http.StatusOK {
		return
	}

	fns := o.onHeader
	o.onHeader = nil

	for _, fn := range fns {
		fn(code)
	}
}

// hold holds the response from now on, unless part of it was sent.
func (o *responseWriter) hold(decide func(status int) szhttp.Hold) {
	if o.sent || o.state != outPass {
		return
	}

	o.header = o.w.Header().Clone()
	o.decide = decide
	o.state = outHoldHead
}

// holdHead asks the stage holding the response what becomes of it,
// status and headers written. An informational status (1xx) is dropped,
// a protocol switch (101) sent: its connection leaves the server.
func (o *responseWriter) holdHead(code int) {
	if code < http.StatusOK && code != http.StatusSwitchingProtocols {
		return
	}

	o.code, o.status = code, code

	decision := szhttp.HoldRelease
	if code != http.StatusSwitchingProtocols {
		decision = o.decide(code)
	}

	switch decision {
	case szhttp.HoldBody:
		o.state = outHoldBody
		// the held body is ResponseBody
		o.capture = true
	case szhttp.HoldDrop:
		o.state = outDrop
	default:
		_ = o.release()
	}
}

// holdBody holds b; a body outgrowing what ResponseBody keeps is sent.
func (o *responseWriter) holdBody(b []byte) (int, error) {
	if o.respBuf.Len()+len(b) <= _maxCapturedBody {
		o.captureBody(b)
		return len(b), nil
	}

	if err := o.release(); err != nil {
		return 0, err
	}

	o.captureBody(b)

	return o.send(b)
}

// send writes b to w, counting the bytes sent.
func (o *responseWriter) send(b []byte) (int, error) {
	n, err := o.w.Write(b)
	o.written += int64(n)

	return n, err
}

// release sends what is held: the headers, the status once written, the
// body once held. Nothing written yet, only the headers are set: the
// server sends them with the status written later, or its implicit 200.
func (o *responseWriter) release() error {
	state := o.state
	if state == outPass {
		return nil
	}

	o.pass()

	// no status written yet
	if o.status == 0 {
		return nil
	}

	o.beforeHeader(o.status)
	o.sent = true
	o.w.WriteHeader(o.status)

	if state != outHoldBody || o.respBuf.Len() == 0 {
		return nil
	}

	_, err := o.send(o.respBuf.Bytes())

	return err
}

// drop drops what is held, false when part of it was sent.
func (o *responseWriter) drop() bool {
	if o.state == outPass {
		return !o.sent
	}

	o.state = outPass
	o.header, o.decide = nil, nil
	o.resetBody()

	return true
}

// pass sets the held headers as the ones of w, and stops holding.
func (o *responseWriter) pass() {
	header := o.w.Header()
	clear(header)

	for k, v := range o.header {
		header[k] = v
	}

	o.state = outPass
	o.header, o.decide = nil, nil
}

// reset the writer for a response to w. The buffer of the body is kept,
// emptied, for the next response, unless it grew too large to pool.
func (o *responseWriter) reset(w http.ResponseWriter) {
	buf := o.respBuf
	buf.Reset()
	if buf.Cap() > _maxPooledBodyBuf {
		buf = bytes.Buffer{}
	}

	*o = responseWriter{w: w, code: http.StatusOK, respBuf: buf}
}

// captureBody keeps a copy of the response body for ResponseBody, after
// CaptureResponse.
func (o *responseWriter) captureBody(b []byte) {
	if !o.capture || o.bodyOverflow {
		return
	}

	if o.respBuf.Len()+len(b) > _maxCapturedBody {
		o.bodyOverflow = true
		o.respBuf.Reset()

		return
	}

	_, _ = o.respBuf.Write(b)
}

// body the captured body: nil without CaptureResponse, or when it was too
// large to capture.
func (o *responseWriter) body() []byte {
	if !o.capture || o.bodyOverflow {
		return nil
	}

	return o.respBuf.Bytes()
}

// resetBody drops the body kept, not the capture.
func (o *responseWriter) resetBody() {
	o.respBuf.Reset()
	o.bodyOverflow = false
}
