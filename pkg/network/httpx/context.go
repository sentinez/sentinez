// Copyright 2025 Duc-Hung Ho.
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
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/a-h/templ"
	"github.com/gorilla/websocket"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szcontext"
	"github.com/sentinez/core/szcrs"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstore/ja4"
	"github.com/sentinez/pkg/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
)

var (
	_ szhttp.Context = (*Context)(nil)
	_ io.Closer      = (*Context)(nil)
)

var (
	_ctxPool = szsync.NewPoolCtr(func() *Context {
		c := &Context{
			BaseContext: szhttp.NewBaseContext(
				defaults.TenantId, defaults.ResourceId),
			x: &edgepb.ContextExtra{},
		}
		c.out.ctx = c

		return c
	})
)

// _maxCapturedBody bounds how much of a proxied response is kept for
// ResponseBody; larger responses are streamed through but not captured.
const _maxCapturedBody = 4 << 20

// _maxPooledBodyBuf drops oversized buffers instead of pooling them.
const _maxPooledBodyBuf = 64 << 10

// _maxBodyPrealloc bounds what Body allocates on the word of the
// Content-Length, before the bytes come: a client declaring a large body
// and sending it slowly holds no more.
const _maxBodyPrealloc = 64 << 10

var _upgrade = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		_ = r       // Ignore the request for origin check
		return true // Allow all origins for simplicity
	},
}

func NewContext(req *http.Request, resp http.ResponseWriter) *Context {
	szlog.Debug("http context: connection: new context")
	hctx := _ctxPool.Get()
	hctx.SetRequestId(szrand.NewULID(szprefix.Request))

	hctx.req = req
	hctx.out.reset(resp)

	if transport := szcontext.GetTransport(req.Context()); transport != nil {
		hctx.ja4 = ja4.Get(transport.GetConnId())
		if szlog.Enabled(szlog.LevelDebug) {
			szlog.Debugf("context: found fingerprint: %s", hctx.ja4)
		}
	}

	hctx.status = http.StatusOK
	hctx.start = time.Now()

	return hctx
}

type Context struct {
	*szhttp.BaseContext
	req *http.Request
	// out the response is written through, never to the writer of the
	// client directly.
	out         outWriter
	respBodyBuf bytes.Buffer
	// capture is set by CaptureResponse: respBodyBuf keeps the body.
	capture bool
	// bodyOverflow is set once a captured body exceeds _maxCapturedBody.
	bodyOverflow bool
	// reqBody the first bytes of the request body, read by the first
	// Body of the request (reqBodyRead).
	reqBody     []byte
	reqBodyRead bool
	x           *edgepb.ContextExtra
	// status the status of the response, 200 until one is written.
	status int
	// ja4 the JA4 fingerprint of the TLS client hello, "" without TLS.
	ja4 string
	// start when the request came.
	start time.Time
}

// X implements [szhttp.Context].
func (c *Context) X() *edgepb.ContextExtra {
	return c.x
}

// The getters of the request return the bytes of its strings, not a copy:
// they are read only (see szhttp.Request), and may be kept past the
// request, the strings being immutable.

// ImmutableRequest implements szhttp.ImmutableRequest.
func (*Context) ImmutableRequest() {}

// VisitRequestHeaders implements szhttp.Context.
func (c *Context) VisitRequestHeaders(visitor func(k []byte, v []byte)) {
	for key, values := range c.req.Header {
		for _, v := range values {
			visitor(bytesconv.S2b(key), bytesconv.S2b(v))
		}
	}
}

// VisitResponseHeaders implements szhttp.Context.
func (c *Context) VisitResponseHeaders(visitor func(k []byte, v []byte)) {
	for key, values := range c.out.Header() {
		for _, v := range values {
			visitor(bytesconv.S2b(key), bytesconv.S2b(v))
		}
	}
}

// Header implements szhttp.Context.
func (c *Context) Header(k []byte) []byte {
	values, ok := c.req.Header[string(k)]
	if !ok || len(values) == 0 {
		return nil
	}

	return bytesconv.S2b(values[0])
}

// Headers implements szhttp.Context.
func (c *Context) Headers() map[string][][]byte {
	headers := make(map[string][][]byte)
	c.VisitRequestHeaders(func(key, value []byte) {
		headers[string(key)] = append(headers[string(key)], value)
	})

	return headers
}

// AddResponseHeader implements szhttp.Context.
func (c *Context) AddResponseHeader(key, value []byte) {
	c.out.Header().Add(headerKey(key), headerValue(value))
}

// Body implements szhttp.Context: the first BodyLimit bytes of the
// request body (the default of the WAF when 0), read once per request. The
// request body then gives them again before the rest, so the upstream
// gets it whole.
func (c *Context) Body() []byte {
	if !c.reqBodyRead {
		c.reqBodyRead = true
		c.reqBody = c.readBody()
	}

	return c.reqBody
}

// readBody reads the first BodyLimit bytes of the request body, and puts
// them back in front of the rest.
func (c *Context) readBody() []byte {
	if c.req.Body == nil || c.req.Body == http.NoBody {
		return nil
	}

	limit := c.BodyLimit()
	if limit == 0 {
		limit = szcrs.DefaultBodyLimitBytes
	}

	var buf bytes.Buffer
	if n := c.req.ContentLength; n > 0 {
		// MinRead more: ReadFrom grows the buffer to read the EOF
		buf.Grow(int(min(n, limit, _maxBodyPrealloc)) + bytes.MinRead)
	}

	// A body cut short (the client left, a read timeout) gives the
	// bytes that came: the rules still see them, the upstream gets the
	// same error after them.
	_, _ = buf.ReadFrom(io.LimitReader(c.req.Body, limit))
	c.req.Body = &replayBody{
		Reader: io.MultiReader(bytes.NewReader(buf.Bytes()), c.req.Body),
		Closer: c.req.Body,
	}

	if buf.Len() == 0 {
		return nil
	}

	return buf.Bytes()
}

// replayBody a request body whose first bytes were read by Body: they
// come again, then the rest.
type replayBody struct {
	io.Reader
	io.Closer
}

// RequestIP implements szhttp.Context.
func (c *Context) RequestIP() []byte {
	// 1. X-Forwarded-For: the client is the first hop
	if xff := c.Header(szbytestr.HeaderXForwardedFor); len(xff) > 0 {
		if i := bytes.IndexByte(xff, ','); i >= 0 {
			xff = xff[:i]
		}

		return szhttp.StripPort(bytes.TrimSpace(xff))
	}

	// 2. X-Real-IP
	if xrip := c.Header(szbytestr.HeaderXRealIP); len(xrip) > 0 {
		return szhttp.StripPort(bytes.TrimSpace(xrip))
	}

	// 3. Fallback: RemoteAddr
	return szhttp.StripPort(bytesconv.S2b(c.req.RemoteAddr))
}

// File implements szhttp.Context.
func (c *Context) File(path string) error {
	http.ServeFile(&c.out, c.req, path)
	return nil
}

// Flush implements szhttp.Context.
func (c *Context) Flush() error {
	return c.out.FlushError()
}

// Host implements szhttp.Context.
func (c *Context) Host() []byte {
	return bytesconv.S2b(c.req.Host)
}

// JA4 implements szhttp.Context.
func (c *Context) JA4() string {
	return c.ja4
}

// Protocol implements szhttp.Context.
func (c *Context) Protocol() string {
	return c.req.Proto
}

// Queries implements szhttp.Context.
func (c *Context) Queries() map[string][][]byte {
	values := c.req.URL.Query()
	queries := make(map[string][][]byte, len(values))
	for k, vs := range values {
		byteValues := make([][]byte, len(vs))
		for i, v := range vs {
			byteValues[i] = []byte(v)
		}
		queries[k] = byteValues
	}
	return queries
}

// Query implements szhttp.Context.
func (c *Context) Query(k []byte) []byte {
	return []byte(c.req.URL.Query().Get(string(k)))
}

// RemoteAddr implements szhttp.Context.
func (c *Context) RemoteAddr() []byte {
	return bytesconv.S2b(c.req.RemoteAddr)
}

// CaptureResponse implements szhttp.Context.
func (c *Context) CaptureResponse() {
	c.capture = true
}

// HoldResponse implements szhttp.Context.
func (c *Context) HoldResponse(decide func(status int) szhttp.Hold) {
	c.out.hold(decide)
}

// ReleaseResponse implements szhttp.Context.
func (c *Context) ReleaseResponse() error {
	return c.out.release()
}

// DropResponse implements szhttp.Context.
func (c *Context) DropResponse() bool {
	return c.out.drop()
}

// ResetResponse implements szhttp.Context. It drops the body kept, not
// CaptureResponse.
func (c *Context) ResetResponse() {
	c.respBodyBuf.Reset()
	c.bodyOverflow = false
}

// ResponseBody implements szhttp.Context. It returns nil without
// CaptureResponse, or when the body was too large to capture.
func (c *Context) ResponseBody() []byte {
	if !c.capture || c.bodyOverflow {
		return nil
	}

	return c.respBodyBuf.Bytes()
}

// ResponseHeader implements szhttp.Context.
func (c *Context) ResponseHeader() map[string][][]byte {
	headers := make(map[string][][]byte)
	c.VisitResponseHeaders(func(key, value []byte) {
		headers[string(key)] = append(headers[string(key)], value)
	})

	return headers
}

// SetBody implements szhttp.Context. b is kept for ResponseBody, after
// CaptureResponse, as a proxied body.
func (c *Context) SetBody(b []byte) {
	_, _ = c.out.Write(b)
}

func (c *Context) SetPath(path []byte) {
	c.req.URL.Path = string(path)
	c.req.URL.RawPath = string(path)
}

// SetHost implements szhttp.Context. host is copied: Host returns it, and
// what it returns is kept past the request (ImmutableRequest).
func (c *Context) SetHost(host []byte) {
	c.setHost(string(host))
}

// setHost sets the host of the request to host, kept as is.
func (c *Context) setHost(host string) {
	c.req.Host = host

	if c.req.URL != nil {
		c.req.URL.Host = host
	}
}

// SetQuery implements szhttp.Context.
func (c *Context) SetQuery(k []byte, v ...[]byte) {
	q := c.req.URL.Query()

	q.Del(string(k))

	for _, value := range v {
		q.Add(string(k), string(value))
	}

	c.req.URL.RawQuery = q.Encode()
}

// SetResponseHeader implements szhttp.Context.
func (c *Context) SetResponseHeader(key []byte, value []byte) {
	c.out.Header().Set(headerKey(key), headerValue(value))
}

// SetStatusCode implements szhttp.Context.
func (c *Context) SetStatusCode(code int) {
	c.out.WriteHeader(code)
}

func (c *Context) SetURI(u []byte) {
	pURL, err := url.Parse(string(u))
	if err != nil {
		return
	}

	c.req.URL = pURL
}

func (c *Context) SetHeader(k, v []byte) {
	c.req.Header.Set(string(k), string(v))
}

// StatusCode implements szhttp.Context.
func (c *Context) StatusCode() int {
	return c.status
}

// TLS implements szhttp.Context.
func (c *Context) TLS() bool {
	return c.Scheme() == httpconst.SchemeSecure
}

// ServerName implements szhttp.Context.
func (c *Context) ServerName() string {
	if c.req.TLS == nil {
		return ""
	}

	return c.req.TLS.ServerName
}

// URI implements szhttp.Context.
func (c *Context) URI() []byte {
	return bytesconv.S2b(c.req.URL.String())
}

// Unwrap implements szhttp.Context.
func (c *Context) Unwrap() any {
	return c
}

func (c *Context) QueryStr() []byte {
	return bytesconv.S2b(c.req.URL.RawQuery)
}

func (c *Context) Context() context.Context {
	return c.req.Context()
}

func (c *Context) RequestTime() time.Time {
	return c.start
}

func (c *Context) Method() []byte {
	return bytesconv.S2b(c.req.Method)
}

func (c *Context) Path() []byte {
	return bytesconv.S2b(c.req.URL.Path)
}

func (c *Context) JSON(statusCode int, body []byte) error {
	c.SetResponseHeader(szbytestr.HeaderContentType, szbytestr.ValueAppJSON)
	c.SetStatusCode(statusCode)

	// Use a JSON encoder to write the data
	encoder := json.NewEncoder(&c.out)
	return encoder.Encode(body)
}

func (c *Context) String(statusCode int, msg []byte) error {
	c.SetResponseHeader(szbytestr.HeaderContentType, szbytestr.ValueTextPlain)
	c.SetStatusCode(statusCode)

	_, err := c.out.Write(msg)

	return err
}

func (c *Context) Render(statusCode int, component templ.Component) error {
	var buf bytes.Buffer
	if err := component.Render(c.Context(), &buf); err != nil {
		return err
	}

	c.SetResponseHeader(szbytestr.HeaderContentType, szbytestr.ValueTextHTML)
	c.SetStatusCode(statusCode)

	_, err := c.out.Write(buf.Bytes())
	return err
}

func (c *Context) Upgrade() (*websocket.Conn, error) {
	// the writer of the client: the upgrader asserts http.Hijacker
	conn, err := _upgrade.Upgrade(c.out.w, c.req, nil)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (c *Context) Scheme() string {
	scheme := httpconst.SchemeInsecure
	if c.req.TLS != nil {
		scheme = httpconst.SchemeSecure
	}

	return scheme
}

// captureBody keeps a copy of the response body for ResponseBody, after
// CaptureResponse.
func (c *Context) captureBody(b []byte) {
	if !c.capture || c.bodyOverflow {
		return
	}

	if c.respBodyBuf.Len()+len(b) > _maxCapturedBody {
		c.bodyOverflow = true
		c.respBodyBuf.Reset()

		return
	}

	_, _ = c.respBodyBuf.Write(b)
}

func (c *Context) Request() *http.Request {
	return c.req
}

func (c *Context) Response() http.ResponseWriter {
	return &c.out
}

func (c *Context) Close() error {
	c.Reset()

	c.req = nil
	c.out.reset(nil)

	c.status, c.ja4, c.start = 0, "", time.Time{}

	// The map of the headers set is kept, emptied, for the next request:
	// Reset would drop it and every request would allocate it again.
	setHeaders := c.x.SetHeaders
	c.x.Reset()
	clear(setHeaders)
	c.x.SetHeaders = setHeaders
	c.respBodyBuf.Reset()

	c.reqBody, c.reqBodyRead = nil, false
	c.capture, c.bodyOverflow = false, false
	if c.respBodyBuf.Cap() > _maxPooledBodyBuf {
		c.respBodyBuf = bytes.Buffer{}
	}

	_ctxPool.Put(c)

	return nil
}
