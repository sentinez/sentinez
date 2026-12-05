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

	"github.com/sentinez/core/szhttp"
)

var _ http.ResponseWriter = (*outWriter)(nil)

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

// outWriter is what the response of a Context is written to, by the
// reverse proxy and by the Context itself: it records the status, keeps
// the body for ResponseBody (CaptureResponse), and holds the response
// (HoldResponse) until a stage releases or drops it.
type outWriter struct {
	ctx *Context
	// w the writer of the client.
	w     http.ResponseWriter
	state outState
	// sent is set once a byte of the response went to w.
	sent bool
	// header the headers of the held response; w.Header() when passing.
	header http.Header
	status int
	decide func(status int) szhttp.Hold
}

// Header implements http.ResponseWriter.
func (o *outWriter) Header() http.Header {
	if o.state == outPass {
		return o.w.Header()
	}

	return o.header
}

// WriteHeader implements http.ResponseWriter. Held, the status and the
// headers wait for the decision of the stage holding them.
func (o *outWriter) WriteHeader(code int) {
	switch o.state {
	case outPass:
		o.ctx.ectx.Request.Status = int32(code)
		o.sent = true
		o.w.WriteHeader(code)
	case outHoldHead:
		o.holdHead(code)
	case outHoldBody, outDrop:
		// written already: superfluous, as for http.ResponseWriter
	}
}

// Write implements http.ResponseWriter.
func (o *outWriter) Write(b []byte) (int, error) {
	if o.state == outHoldHead {
		o.WriteHeader(http.StatusOK)
	}

	switch o.state {
	case outHoldBody:
		return o.holdBody(b)
	case outDrop:
		return len(b), nil
	}

	o.ctx.captureBody(b)
	o.sent = true

	return o.w.Write(b)
}

// FlushError is what http.ResponseController and Context.Flush call:
// a held response has nothing to flush.
func (o *outWriter) FlushError() error {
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
func (o *outWriter) Unwrap() http.ResponseWriter {
	return o.w
}

// hold holds the response from now on, unless part of it was sent.
func (o *outWriter) hold(decide func(status int) szhttp.Hold) {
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
func (o *outWriter) holdHead(code int) {
	if code < http.StatusOK && code != http.StatusSwitchingProtocols {
		return
	}

	o.ctx.ectx.Request.Status = int32(code)
	o.status = code

	decision := szhttp.HoldRelease
	if code != http.StatusSwitchingProtocols {
		decision = o.decide(code)
	}

	switch decision {
	case szhttp.HoldBody:
		o.state = outHoldBody
		// the held body is ResponseBody
		o.ctx.capture = true
	case szhttp.HoldDrop:
		o.state = outDrop
	default:
		_ = o.release()
	}
}

// holdBody holds b; a body outgrowing what ResponseBody keeps is sent.
func (o *outWriter) holdBody(b []byte) (int, error) {
	if o.ctx.respBodyBuf.Len()+len(b) <= _maxCapturedBody {
		o.ctx.captureBody(b)
		return len(b), nil
	}

	if err := o.release(); err != nil {
		return 0, err
	}

	o.ctx.captureBody(b)

	return o.w.Write(b)
}

// release sends what is held: the headers, the status once written, the
// body once held. Nothing written yet, only the headers are set: the
// server sends them with the status written later, or its implicit 200.
func (o *outWriter) release() error {
	state := o.state
	if state == outPass {
		return nil
	}

	o.pass()

	// no status written yet
	if o.status == 0 {
		return nil
	}

	o.sent = true
	o.w.WriteHeader(o.status)

	if state != outHoldBody || o.ctx.respBodyBuf.Len() == 0 {
		return nil
	}

	_, err := o.w.Write(o.ctx.respBodyBuf.Bytes())

	return err
}

// drop drops what is held, false when part of it was sent.
func (o *outWriter) drop() bool {
	if o.state == outPass {
		return !o.sent
	}

	o.state = outPass
	o.header, o.decide = nil, nil
	o.ctx.ResetResponse()

	return true
}

// pass sets the held headers as the ones of w, and stops holding.
func (o *outWriter) pass() {
	header := o.w.Header()
	clear(header)

	for k, v := range o.header {
		header[k] = v
	}

	o.state = outPass
	o.header, o.decide = nil, nil
}

// reset readies o for the response w of a new request.
func (o *outWriter) reset(w http.ResponseWriter) {
	*o = outWriter{ctx: o.ctx, w: w}
}
