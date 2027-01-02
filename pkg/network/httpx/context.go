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
	"context"
	"crypto/tls"
	"io"
	"maps"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szcontext"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/defense/szcrs"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
)

var (
	_ szhttp.Context = (*Context)(nil)
	_ io.Closer      = (*Context)(nil)
)

var (
	_ctxPool = szsync.NewPoolCtr(func() *Context {
		return &Context{
			BaseContext: szhttp.NewBaseContext(
				defaults.TenantId, defaults.ResourceId),
			x: &edgepb.ContextExtra{},
		}
	})
)

// The forward headers as the keys of an http.Header: X-Real-IP is not,
// and Header.Get would canonicalize it, allocating, on every request.
var (
	_keyXForwardedFor = textproto.CanonicalMIMEHeaderKey(
		httpconst.HeaderXForwardedFor)
	_keyXRealIP = textproto.CanonicalMIMEHeaderKey(httpconst.HeaderXRealIP)
)

// The headers net/http takes out of the http.Header of a request.
var (
	_keyHost             = []byte(httpconst.HeaderHost)
	_keyTransferEncoding = []byte(httpconst.HeaderTransferEncoding)
	_keyTrailer          = []byte(httpconst.HeaderTrailer)
)

// _maxKeptValues the most values a Context of the pool keeps room for.
const _maxKeptValues = 16

// NewContext the context of req, answered through resp. The forward
// headers of req name the client only when it comes from one of proxies.
func NewContext(req *http.Request, resp http.ResponseWriter,
	proxies szhttp.TrustedProxies) *Context {
	// not Debug: boxing the message allocates, logged or not
	szlog.DebugFn(func() string {
		return "http context: connection: new context"
	})

	hctx := _ctxPool.Get()
	hctx.SetRequestId(szrand.NewULID(prefix.Request))

	hctx.req.Request = req
	hctx.trailer = trailerLine(req.Trailer)
	hctx.proxies = proxies
	hctx.resp.reset(resp)

	if h := szcontext.GetHello(req.Context()); h != nil {
		// what the handshake found: the namespace its server name
		// resolved to is the one of the request (secure.DomainBased)
		hctx.ja4, hctx.x.Namespace = h.JA4, h.Namespace
		if szlog.Enabled(szlog.LevelDebug) {
			szlog.Debugf("context: found fingerprint: %s", hctx.ja4)
		}
	}

	hctx.start = time.Now()

	return hctx
}

type Context struct {
	*szhttp.BaseContext
	// x the state of the request the handlers of the chain share.
	x *edgepb.ContextExtra
	// req the request, and its body once read.
	req request
	// resp the response is written through, never to the writer of the
	// client directly.
	resp responseWriter

	// ja4 the JA4 fingerprint of the TLS client hello, "" without TLS.
	ja4 string
	// start when the request came.
	start time.Time
	// proxies the proxies whose forward headers RequestIP reads.
	proxies szhttp.TrustedProxies
	// ip the client, set by the first RequestIP of the request.
	ip []byte
	// values what HeaderValues and QueryValues return, reused by the next.
	values [][]byte
	// host the Host of the request as the line of a header.
	host [1]string
	// trailer the Trailer header, nil without one: net/http writes the
	// trailers in its map while the upstream gets the body.
	trailer []string
}

// X implements [szhttp.Context].
func (c *Context) X() any {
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
		if key == httpconst.HeaderHost {
			// not the host of the request, see lines
			continue
		}

		for _, v := range values {
			visitor(bytesconv.S2b(key), bytesconv.S2b(v))
		}
	}

	for _, key := range [...][]byte{
		_keyHost, _keyTransferEncoding, _keyTrailer,
	} {
		for _, v := range c.movedLines(key) {
			visitor(key, bytesconv.S2b(v))
		}
	}
}

// lines the lines of the request header k, its name in any case: a canonical
// one is found without canonicalizing it. Host is the one the request is
// routed by: HTTP/2 and HTTP/3 clients may send another one beside
// :authority, which nothing reads.
func (c *Context) lines(k []byte) []string {
	lines, ok := c.req.Header[string(k)]
	if ok && len(k) != len(_keyHost) {
		return lines
	}

	// looked up only, never kept: k itself, not a copy
	key := http.CanonicalHeaderKey(bytesconv.B2s(k))
	if key == httpconst.HeaderHost {
		return c.movedLines(_keyHost)
	}

	if lines, ok = c.req.Header[key]; ok {
		return lines
	}

	return c.movedLines(bytesconv.S2b(key))
}

// movedLines the lines of the header key, canonical, when it is one net/http
// takes out of the headers and the headers have none.
func (c *Context) movedLines(key []byte) []string {
	switch string(key) {
	case httpconst.HeaderHost:
		if c.req.Host == "" {
			return nil
		}

		c.host[0] = c.req.Host

		return c.host[:]
	case httpconst.HeaderTransferEncoding:
		if _, ok := c.req.Header[httpconst.HeaderTransferEncoding]; !ok {
			return c.req.TransferEncoding
		}
	case httpconst.HeaderTrailer:
		if _, ok := c.req.Header[httpconst.HeaderTrailer]; !ok {
			return c.trailer
		}
	}

	return nil
}

// trailerLine the Trailer header of a request whose trailers are trailer,
// nil without any.
func trailerLine(trailer http.Header) []string {
	if len(trailer) == 0 {
		return nil
	}

	names := slices.Sorted(maps.Keys(trailer))

	return []string{strings.Join(names, ", ")}
}

// VisitResponseHeaders implements szhttp.Context.
func (c *Context) VisitResponseHeaders(visitor func(k []byte, v []byte)) {
	for key, values := range c.resp.Header() {
		for _, v := range values {
			visitor(bytesconv.S2b(key), bytesconv.S2b(v))
		}
	}
}

// Header implements szhttp.Context. k is case insensitive, as in hertz.
func (c *Context) Header(k []byte) []byte {
	values := c.lines(k)
	if len(values) == 0 {
		return nil
	}

	return bytesconv.S2b(values[0])
}

// HeaderValues implements szhttp.Context: k as Header takes it.
func (c *Context) HeaderValues(k []byte) [][]byte {
	c.values = c.values[:0]
	for _, v := range c.lines(k) {
		c.values = append(c.values, bytesconv.S2b(v))
	}

	return c.values
}

// Headers implements szhttp.Context.
func (c *Context) Headers() map[string][][]byte {
	headers := byteValues(c.req.Header)
	delete(headers, httpconst.HeaderHost)

	for _, key := range [...][]byte{
		_keyHost, _keyTransferEncoding, _keyTrailer,
	} {
		for _, v := range c.movedLines(key) {
			headers[string(key)] = append(
				headers[string(key)], bytesconv.S2b(v))
		}
	}

	return headers
}

// HasHeader implements szhttp.Context.
func (c *Context) HasHeader(k []byte) bool {
	if len(c.lines(k)) > 0 {
		return true
	}

	// one without a value
	_, ok := c.req.Header[http.CanonicalHeaderKey(bytesconv.B2s(k))]

	return ok
}

// AddResponseHeader implements szhttp.Context.
func (c *Context) AddResponseHeader(key, value []byte) {
	c.resp.Header().Add(headerKey(key), headerValue(value))
}

// Body implements szhttp.Context: the first BodyLimit bytes of the
// request body (the default of the WAF when 0), read once per request. The
// request body then gives them again before the rest, so the upstream
// gets it whole.
func (c *Context) Body() []byte {
	limit := c.BodyLimit()
	if limit == 0 {
		limit = szcrs.DefaultBodyLimitBytes
	}

	return c.req.body(limit)
}

// RequestIP implements szhttp.Context: the peer of the connection, or,
// when it is a trusted proxy, the client its forward headers name (see
// szhttp.TrustedProxies.ClientIP).
func (c *Context) RequestIP() []byte {
	if c.ip == nil {
		c.ip = c.clientIP()
	}

	return c.ip
}

// clientIP the client of the request.
func (c *Context) clientIP() []byte {
	// the peer is checked first: an untrusted one builds no xff
	peer := szhttp.StripPort(bytesconv.S2b(c.req.RemoteAddr))
	if !c.proxies.Trusts(peer) {
		return peer
	}

	// a few lines on the stack: ClientIP keeps none
	var buf [4][]byte
	xff := buf[:0]
	for _, line := range c.req.Header[_keyXForwardedFor] {
		xff = append(xff, bytesconv.S2b(line))
	}

	var realIP []byte
	if v := c.req.Header[_keyXRealIP]; len(v) > 0 {
		realIP = bytesconv.S2b(v[0])
	}

	return c.proxies.ClientIP(peer, xff, realIP)
}

// File implements szhttp.Context.
func (c *Context) File(path string) error {
	http.ServeFile(&c.resp, c.req.Request, path)
	return nil
}

// Flush implements szhttp.Context.
func (c *Context) Flush() error {
	return c.resp.FlushError()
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
	return byteValues(queryValues(c.req.URL.RawQuery))
}

// Query implements szhttp.Context: the first value of k, found without
// parsing the whole query.
func (c *Context) Query(k []byte) []byte {
	v, _ := queryValue(c.req.URL.RawQuery, bytesconv.B2s(k))

	return bytesconv.S2b(v)
}

// QueryValues implements szhttp.Context: found without parsing the whole
// query into a map.
func (c *Context) QueryValues(k []byte) [][]byte {
	c.values = appendQueryValues(
		c.values[:0], c.req.URL.RawQuery, bytesconv.B2s(k))

	return c.values
}

// HasQuery implements szhttp.Context: k as Queries gives it, found
// without parsing the whole query.
func (c *Context) HasQuery(k []byte) bool {
	_, ok := queryValue(c.req.URL.RawQuery, bytesconv.B2s(k))

	return ok
}

// RemoteAddr implements szhttp.Context.
func (c *Context) RemoteAddr() []byte {
	return bytesconv.S2b(c.req.RemoteAddr)
}

// CaptureResponse implements szhttp.Context.
func (c *Context) CaptureResponse() {
	c.resp.capture = true
}

// OnResponseHeader implements szhttp.Context.
func (c *Context) OnResponseHeader(fn func(status int)) {
	c.resp.onResponseHeader(fn)
}

// HoldResponse implements szhttp.Context.
func (c *Context) HoldResponse(decide func(status int) szhttp.Hold) {
	c.resp.hold(decide)
}

// ReleaseResponse implements szhttp.Context.
func (c *Context) ReleaseResponse() error {
	return c.resp.release()
}

// DropResponse implements szhttp.Context.
func (c *Context) DropResponse() bool {
	return c.resp.drop()
}

// ResetResponse implements szhttp.Context. It drops the body kept, not
// CaptureResponse.
func (c *Context) ResetResponse() {
	c.resp.resetBody()
}

// ResponseBody implements szhttp.Context. It returns nil without
// CaptureResponse, or when the body was too large to capture.
func (c *Context) ResponseBody() []byte {
	return c.resp.body()
}

// ResponseHeader implements szhttp.Context.
func (c *Context) ResponseHeader() map[string][][]byte {
	return byteValues(c.resp.Header())
}

// SetBody implements szhttp.Context. b is kept for ResponseBody, after
// CaptureResponse, as a proxied body.
func (c *Context) SetBody(b []byte) {
	_, _ = c.resp.Write(b)
}

// SetPath implements szhttp.Context. path is percent-encoded: URL.Path
// gets its decoding, and URL.RawPath path itself when the two differ, so
// an escape such as %2F reaches the upstream as is. A path that is not a
// valid encoding is taken as decoded.
func (c *Context) SetPath(path []byte) {
	raw := c.pathString(path)

	decoded, err := url.PathUnescape(raw)
	if err != nil {
		c.req.URL.Path = raw
		c.req.URL.RawPath = ""

		return
	}

	c.req.URL.Path = decoded
	c.req.URL.RawPath = ""

	if decoded != raw {
		c.req.URL.RawPath = raw
	}
}

// pathString returns path as a string: the end of the current path when it
// is the same, as after a route trimmed its location, else a copy.
func (c *Context) pathString(path []byte) string {
	for _, s := range [...]string{c.req.URL.RawPath, c.req.URL.Path} {
		if strings.HasSuffix(s, bytesconv.B2s(path)) {
			return s[len(s)-len(path):]
		}
	}

	return string(path)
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
	c.resp.Header().Set(headerKey(key), headerValue(value))
}

// SetStatusCode implements szhttp.Context.
func (c *Context) SetStatusCode(code int) {
	c.resp.WriteHeader(code)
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

// SetSharedHeader sets the request header key, canonical, to values, kept
// as is: the caller shares them between requests, and never writes them.
// Their capacity is cut, so adding to the header copies them.
func (c *Context) SetSharedHeader(key string, values []string) {
	c.req.Header[key] = values[:len(values):len(values)]
}

// StatusCode implements szhttp.Context.
func (c *Context) StatusCode() int {
	return c.resp.code
}

// ResponseSize implements szhttp.Context.
func (c *Context) ResponseSize() int64 {
	return c.resp.written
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

// TLSGroup implements szhttp.Context.
func (c *Context) TLSGroup() tls.CurveID {
	if c.req.TLS == nil {
		return 0
	}

	return c.req.TLS.CurveID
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

// Path implements szhttp.Context.
func (c *Context) Path() []byte {
	return szhttp.CollapseSlashes(bytesconv.S2b(c.req.URL.Path))
}

// EscapedPath implements szhttp.Context.
func (c *Context) EscapedPath() []byte {
	return bytesconv.S2b(c.req.URL.EscapedPath())
}

// Respond implements szhttp.Context: body, of contentType, is written as
// is.
func (c *Context) Respond(statusCode int, contentType, body []byte) error {
	c.SetResponseHeader(szbytestr.HeaderContentType, contentType)
	c.SetStatusCode(statusCode)

	_, err := c.resp.Write(body)

	return err
}

// Upgrade upgrades the request to a WebSocket when a page of one of origins
// (eg "https://console.example.com") opened it, see allowedOrigin; else it
// answers 403 and returns the error.
func (c *Context) Upgrade(origins []string) (*websocket.Conn, error) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return allowedOrigin(r, origins)
		},
	}

	// the writer of the client: the upgrader asserts http.Hijacker
	conn, err := upgrader.Upgrade(c.resp.w, c.req.Request, nil)
	if err != nil {
		return nil, err
	}

	// the status the upgrader wrote, past the response writer
	c.resp.code, c.resp.sent = http.StatusSwitchingProtocols, true

	return conn, nil
}

// allowedOrigin tells whether r may open a WebSocket: CORS does not apply to
// it, so the page of any site could, with the cookies of its visitor. A
// request without Origin comes from no browser; one with cookies is refused
// all the same, nothing telling who sent them.
func allowedOrigin(r *http.Request, origins []string) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return slices.Contains(origins, origin)
	}

	return r.Header.Get("Cookie") == ""
}

func (c *Context) Scheme() string {
	scheme := httpconst.SchemeInsecure
	if c.req.TLS != nil {
		scheme = httpconst.SchemeSecure
	}

	return scheme
}

func (c *Context) Request() *http.Request {
	return c.req.Request
}

func (c *Context) Response() http.ResponseWriter {
	return &c.resp
}

// releaseValues empties the buffer of HeaderValues and QueryValues for the
// next request, dropped when a request made it large.
func (c *Context) releaseValues() {
	if cap(c.values) > _maxKeptValues {
		c.values = nil

		return
	}

	clear(c.values[:cap(c.values)])
	c.values = c.values[:0]
}

func (c *Context) Close() error {
	c.Reset()

	c.req = request{}
	// keeps the buffer of the captured body, emptied, for the next request
	c.resp.reset(nil)

	c.ja4, c.start = "", time.Time{}
	c.proxies, c.ip = szhttp.TrustedProxies{}, nil
	c.host, c.trailer = [1]string{}, nil
	c.releaseValues()

	// The map of the headers set is kept, emptied, for the next request:
	// Reset would drop it and every request would allocate it again.
	setHeaders := c.x.SetHeaders
	c.x.Reset()
	clear(setHeaders)
	c.x.SetHeaders = setHeaders

	_ctxPool.Put(c)

	return nil
}
