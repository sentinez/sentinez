// Copyright 2011 The Go Authors.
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
	"net/http"
	"net/http/httputil"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
)

// _keyCDNLoop httpconst.HeaderCDNLoop as the key of an http.Header.
var _keyCDNLoop = textproto.CanonicalMIMEHeaderKey(httpconst.HeaderCDNLoop)

// _firstLoop the CDN-Loop of a request no edge forwarded yet. Read only.
var _firstLoop = []string{szhttp.LoopId}

func NewReverseProxy(
	target string, trans http.RoundTripper) (szhttp.ReverseProxy, error) {
	urlParsed, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	client := httputil.NewSingleHostReverseProxy(urlParsed)
	client.Transport = trans
	client.ModifyResponse = stripAltSvc
	client.BufferPool = _copyBufs

	return &ReverseProxy{
		client: client,
		host:   urlParsed.Host,
	}, nil
}

type ReverseProxy struct {
	client *httputil.ReverseProxy
	host   string
}

func (p *ReverseProxy) Serve(ctx szhttp.Context) {
	if p == nil {
		_ = szhttp.NotFound(ctx)
		szlog.Errorf("target not found in reverse proxy memory")
		return
	}

	nctx, ok := ctx.Unwrap().(*Context)
	if !ok {
		_ = szhttp.InternalServerError(ctx)
		szlog.Errorf("request context not supported")
		return
	}

	if nctx.req.bodyTimedOut() {
		_ = szhttp.String(ctx, http.StatusRequestTimeout,
			szbytestr.RequestTimeout)
		return
	}

	if !nctx.markLoop() {
		_ = szhttp.LoopDetected(ctx)
		return
	}

	// a string, immutable: no copy
	nctx.setHost(p.host)
	nctx.keepWebsocketOnly()
	nctx.keepEdgeHeaders()
	nctx.resp.keepHeader()

	// the status and the body go through the out writer of the context:
	// recorded, captured and held as its stages asked
	p.client.ServeHTTP(nctx.Response(), nctx.Request())
}

// CloseIdleConnections implements szhttp.ReverseProxy.
func (p *ReverseProxy) CloseIdleConnections() {
	if t, ok := p.client.Transport.(idleCloser); ok {
		t.CloseIdleConnections()
	}
}

// markLoop adds the edge to the CDN-Loop header of the request, false when
// it went through the edge too many times already.
func (c *Context) markLoop() bool {
	lines := c.req.Header[_keyCDNLoop]
	if len(lines) == 0 {
		c.SetSharedHeader(_keyCDNLoop, _firstLoop)
		return true
	}

	value, ok := szhttp.NextLoop(lines)
	if ok {
		c.req.Header[_keyCDNLoop] = []string{value}
	}

	return ok
}

// keepWebsocketOnly drops the Upgrade header of the request but to
// websocket: the proxy tunnels any protocol the upstream switches to, and
// the requests inside, as of h2c, would skip the chain.
func (c *Context) keepWebsocketOnly() {
	lines := c.req.Header[httpconst.HeaderUpgrade]
	if len(lines) == 1 &&
		strings.EqualFold(lines[0], httpconst.ValueWebsocket) {
		return
	}

	delete(c.req.Header, httpconst.HeaderUpgrade)
}

// keepEdgeHeaders takes the headers the edge set out of the Connection
// header: the proxy removes the ones it names, which only the client may
// lose.
func (c *Context) keepEdgeHeaders() {
	value, ok := szhttp.ConnectionWithout(
		c.req.Header[httpconst.HeaderConnection], c.x.GetSetHeaders())
	if !ok {
		return
	}

	if value == "" {
		delete(c.req.Header, httpconst.HeaderConnection)
		return
	}

	c.req.Header[httpconst.HeaderConnection] = []string{value}
}

// idleCloser a transport that can close its idle connections, as
// *http.Transport.
type idleCloser interface {
	CloseIdleConnections()
}

// stripAltSvc drops the upstream's Alt-Svc: it describes the upstream, not
// the proxy, so clients must only see the one the proxy itself sets.
func stripAltSvc(resp *http.Response) error {
	resp.Header.Del(httpconst.HeaderAltSvc)
	return nil
}
