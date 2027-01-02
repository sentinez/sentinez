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

package httphz

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"slices"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/network"
	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsync"
	netstd "github.com/sentinez/contrib/httphz/net/std"
	"github.com/sentinez/core/szcontext"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

var (
	_ szhttp.Context = (*Context)(nil)
	_ io.Closer      = (*Context)(nil)

	// _querySep what comes before the query of a URI.
	_querySep = []byte{'?'}

	_ctxPool = szsync.NewPoolCtr(func() *Context {
		return &Context{
			BaseContext: &szhttp.BaseContext{},
			x:           &edgepb.ContextExtra{},
		}
	})
)

// NewContext the context of the request c. Its forward headers name the
// client only when it comes from one of proxies.
func NewContext(ctx context.Context, c *app.RequestContext,
	proxies szhttp.TrustedProxies) *Context {
	hctx := _ctxPool.Get()
	hctx.SetRequestId(szrand.NewULID(prefix.Request))
	hctx.req = c
	hctx.ctx = ctx
	hctx.proxies = proxies

	if h := szcontext.GetHello(ctx); h != nil {
		// what the handshake found: the namespace its server name
		// resolved to is the one of the request (secure.DomainBased)
		hctx.ja4, hctx.x.Namespace = h.JA4, h.Namespace
		if szlog.Enabled(szlog.LevelDebug) {
			szlog.Debugf("context: found fingerprint: %s", hctx.ja4)
		}
	}

	hctx.start = time.Now()
	hctx.trackBody()

	return hctx
}

type Context struct {
	*szhttp.BaseContext
	req *app.RequestContext
	ctx context.Context

	x *edgepb.ContextExtra
	// ja4 the JA4 fingerprint of the TLS client hello, "" without TLS.
	ja4 string
	// start when the request came.
	start time.Time
	// proxies the proxies whose forward headers RequestIP reads.
	proxies szhttp.TrustedProxies
	// ip the client, set by the first RequestIP of the request.
	ip []byte
	// body the request body, read by the first Body of the request.
	body requestBody
}

// X implements [szhttp.Context].
func (c *Context) X() any {
	return c.x
}

func (c *Context) SetHost(h []byte) {
	c.req.Request.SetHost(bytesToString(h))
}

func (c *Context) AddResponseHeader(key, value []byte) {
	c.req.Response.Header.Add(bytesToString(key), bytesToString(value))
}

func (c *Context) Flush() error {
	return c.req.Flush()
}

func (c *Context) Header(k []byte) []byte {
	return c.req.GetHeader(bytesToString(k))
}

func (c *Context) Query(k []byte) []byte {
	return []byte(c.req.Query(bytesToString(k)))
}

// HeaderValues implements szhttp.Request.
func (c *Context) HeaderValues(k []byte) [][]byte {
	return c.req.Request.Header.PeekAll(bytesToString(k))
}

// QueryValues implements szhttp.Request: hertz keeps a pair that is not a
// valid encoding as is.
func (c *Context) QueryValues(k []byte) [][]byte {
	return c.req.QueryArgs().PeekAll(bytesToString(k))
}

// HasHeader implements szhttp.Request.
func (c *Context) HasHeader(k []byte) bool {
	found := false
	c.req.VisitAllHeaders(func(key, _ []byte) {
		found = found || bytes.EqualFold(key, k)
	})

	return found
}

// HasQuery implements szhttp.Request.
func (c *Context) HasQuery(k []byte) bool {
	return c.req.QueryArgs().Has(bytesToString(k))
}

func (c *Context) RemoteAddr() []byte {
	return []byte(c.req.RemoteAddr().String())
}

func (c *Context) ResponseHeader() map[string][][]byte {
	headers := make(map[string][][]byte)
	c.req.Response.Header.VisitAll(func(key, value []byte) {
		headers[bytesToString(key)] = append(headers[bytesToString(key)], value)
	})

	return headers
}

func (c *Context) Scheme() string {
	return bytesToString(c.req.Request.Scheme())
}

func (c *Context) SetHeader(key, value []byte) {
	c.req.Request.Header.Set(bytesToString(key), bytesToString(value))
}

func (c *Context) SetQuery(key []byte, values ...[]byte) {
	for _, v := range values {
		c.req.Request.URI().QueryArgs().
			Add(bytesToString(key), bytesToString(v))
	}
}

func (c *Context) SetResponseHeader(key, value []byte) {
	c.req.Response.Header.Set(bytesToString(key), bytesToString(value))
}

func (c *Context) SetURI(u []byte) {
	c.req.Request.SetRequestURI(bytesToString(u))
}

func (c *Context) QueryStr() []byte {
	return c.req.URI().QueryString()
}

func (c *Context) SetPath(path []byte) {
	c.req.URI().SetPath(bytesToString(path))
}

func (c *Context) VisitResponseHeaders(visitor func(k []byte, v []byte)) {
	c.req.Response.Header.VisitAll(func(key, value []byte) {
		visitor(key, value)
	})
}

func (c *Context) Protocol() string {
	return c.req.Request.Header.GetProtocol()
}

// CaptureResponse implements szhttp.Context: ResponseBody reads the body
// anyway.
func (*Context) CaptureResponse() {}

// OnResponseHeader implements szhttp.Context: fasthttp sends the response
// once the handler returned, so fn is never called; the stage sets the
// headers after next instead.
func (*Context) OnResponseHeader(func(status int)) {}

// HoldResponse implements szhttp.Context: fasthttp sends the response
// once the handler returned, so it is held anyway; decide is never called,
// the stage inspects the response when its handler returns.
func (*Context) HoldResponse(func(status int) szhttp.Hold) {}

// ReleaseResponse implements szhttp.Context: fasthttp sends it.
func (*Context) ReleaseResponse() error { return nil }

// DropResponse implements szhttp.Context.
func (c *Context) DropResponse() bool {
	c.req.Response.Reset()
	return true
}

func (c *Context) ResetResponse() {
	c.req.Response.Reset()
}

func (c *Context) SetBody(body []byte) {
	c.req.Response.SetBody(body)
}

func (c *Context) SetStatusCode(code int) {
	c.req.SetStatusCode(code)
}

func (c *Context) StatusCode() int {
	return c.req.Response.StatusCode()
}

// ResponseSize implements szhttp.Context: a streamed body counts as its
// Content-Length, 0 without one.
func (c *Context) ResponseSize() int64 {
	resp := &c.req.Response
	if resp.IsBodyStream() {
		return int64(max(resp.Header.ContentLength(), 0))
	}

	return int64(len(resp.Body()))
}

// URI implements szhttp.Context: the path and the query, as the other
// engines give it.
func (c *Context) URI() []byte {
	uri := c.req.URI()

	path, query := uri.PathOriginal(), uri.QueryString()
	if len(query) == 0 {
		return bytes.Clone(path)
	}

	return slices.Concat(path, _querySep, query)
}

func (c *Context) VisitRequestHeaders(visitor func(k []byte, v []byte)) {
	c.req.VisitAllHeaders(func(key, value []byte) {
		visitor(key, value)
	})
}

func (c *Context) GetContext() context.Context {
	return c.Context()
}

func (c *Context) Headers() map[string][][]byte {
	headers := make(map[string][][]byte)
	c.req.VisitAllHeaders(func(key, value []byte) {
		headers[bytesToString(key)] = append(headers[bytesToString(key)], value)
	})

	return headers
}

func (c *Context) Host() []byte {
	return c.req.Request.Host()
}

// RequestIP implements szhttp.Context: the peer of the connection, or,
// when it is a trusted proxy, the client its forward headers name (see
// szhttp.TrustedProxies.ClientIP). Not the ClientIP of hertz, which
// trusts the headers of every peer.
func (c *Context) RequestIP() []byte {
	if c.ip == nil {
		c.ip = c.proxies.ClientIP(c.RemoteAddr(),
			c.req.Request.Header.PeekAll(httpconst.HeaderXForwardedFor),
			c.req.Request.Header.Peek(httpconst.HeaderXRealIP))
	}

	return c.ip
}

func (c *Context) JA4() string {
	return c.ja4
}

func (c *Context) Method() []byte {
	return c.req.Request.Method()
}

func (c *Context) Queries() map[string][][]byte {
	params := make(map[string][][]byte)

	c.req.VisitAllQueryArgs(func(key, value []byte) {
		k := bytesToString(key)
		params[k] = append(params[k], value)
	})

	return params
}

func (c *Context) TLS() bool {
	return c.Scheme() == httpconst.SchemeSecure
}

// ServerName implements szhttp.Request: the SNI of the TLS conn of the
// request, "" on a plain one. The conn is the one the server accepted
// (withTLSConn): the one of an HTTP/2 request is of its stream.
func (c *Context) ServerName() string {
	conn, ok := c.tlsConn()
	if !ok {
		return ""
	}

	return conn.ConnectionState().ServerName
}

// TLSGroup implements szhttp.Request, of the conn of ServerName.
func (c *Context) TLSGroup() tls.CurveID {
	conn, ok := c.tlsConn()
	if !ok {
		return 0
	}

	return conn.Group()
}

// tlsConn the TLS conn the request came on, false on a plain one.
func (c *Context) tlsConn() (*netstd.TLSConn, bool) {
	conn, ok := c.ctx.Value(tlsConnKey{}).(*netstd.TLSConn)

	return conn, ok
}

// tlsConnKey the key of the TLS conn in the context of its requests.
type tlsConnKey struct{}

// withTLSConn ctx with conn, if it is a TLS one, for tlsConn.
func withTLSConn(ctx context.Context, conn network.Conn) context.Context {
	if _, ok := conn.(*netstd.TLSConn); !ok {
		return ctx
	}

	return context.WithValue(ctx, tlsConnKey{}, conn)
}

func (c *Context) RequestTime() time.Time {
	return c.start
}

func (c *Context) Context() context.Context {
	c.req.GetConn()
	return c.ctx
}

// Respond implements szhttp.Context: body, of contentType, is written as
// is.
func (c *Context) Respond(statusCode int, contentType, body []byte) error {
	c.req.SetContentTypeBytes(contentType)
	c.req.SetStatusCode(statusCode)

	_, err := c.req.Write(body)
	return err
}

func (c *Context) File(path string) error {
	c.req.File(path)
	return nil
}

// Path implements szhttp.Context: not the Path of the URI, which resolves
// the dot segments the upstream gets.
func (c *Context) Path() []byte {
	return szhttp.DecodePath(c.EscapedPath())
}

// EscapedPath implements szhttp.Context: the path as the client sent it, or
// as SetPath set it.
func (c *Context) EscapedPath() []byte {
	return c.req.Request.URI().PathOriginal()
}

func (c *Context) Unwrap() any {
	return c.req
}

func (c *Context) Close() error {
	c.closeCutBody()
	c.Reset()

	c.req = nil
	c.ctx = nil
	c.ja4, c.start = "", time.Time{}
	c.proxies, c.ip = szhttp.TrustedProxies{}, nil
	c.body = requestBody{}
	c.x.Reset()

	_ctxPool.Put(c)

	return nil
}
