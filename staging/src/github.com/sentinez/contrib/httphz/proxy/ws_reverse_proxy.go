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

package proxyhz

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/gorilla/websocket"
	hzws "github.com/hertz-contrib/websocket"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
)

// the prefixes of the targets wsURL maps to ws schemes
const (
	_https = httpconst.SchemeSecure + "://"
	_http  = httpconst.SchemeInsecure + "://"
)

const _headerWSProtocol = "Sec-Websocket-Protocol"

// NewWSReverseProxy a proxy of the websockets to target ("http://host" or
// "https://host"), dialing as websocket.DefaultDialer does, an https one
// with tlsConfig (nil: the defaults), but at an address guard refuses. Each
// websocket holds a place of conns (nil: unbounded).
func NewWSReverseProxy(target string, tlsConfig *tls.Config,
	guard szhttp.UpstreamGuard, conns szhttp.ConnQuota) *WSReverseProxy {
	tcp := &net.Dialer{Control: guard.Control}
	dialer := *websocket.DefaultDialer
	dialer.TLSClientConfig = tlsConfig
	dialer.NetDialContext = func(ctx context.Context, network, addr string,
	) (net.Conn, error) {
		return szhttp.DialIn(conns, func() (net.Conn, error) {
			return tcp.DialContext(ctx, network, addr)
		})
	}

	return &WSReverseProxy{
		target:   target,
		dialer:   &dialer,
		upgrader: &hzws.HertzUpgrader{},
	}
}

type WSReverseProxy struct {
	target   string
	dialer   *websocket.Dialer
	upgrader *hzws.HertzUpgrader
}

// Serve dials the upstream with the request URI and the headers the HTTP
// proxy sends, once the handshake of the client is valid, and relays the
// messages of both until one leaves. The connection to the upstream is
// closed with the request, whatever ends it.
func (p *WSReverseProxy) Serve(ctx szhttp.Context) {
	rctx, ok := ctx.Unwrap().(*app.RequestContext)
	if !ok {
		_ = szhttp.String(ctx, http.StatusInternalServerError,
			szbytestr.InternalServerError)

		szlog.Errorf("request context not supported")

		return
	}

	p.serve(ctx, rctx)
}

func (p *WSReverseProxy) serve(ctx szhttp.Context, rctx *app.RequestContext) {
	// It checks the handshake and answers a wrong one. The client is only
	// upgraded once serve returned.
	var upstream *websocket.Conn
	err := p.upgrader.Upgrade(rctx, func(client *hzws.Conn) {
		relay(client, upstream)
	})
	if err != nil {
		szlog.Debugf("websocket: handshake: %v", err)
		return
	}

	upstream, err = p.dial(ctx, rctx)
	if err != nil {
		szlog.Errorf("websocket: dial the upstream: %v", err)
		return
	}

	if protocol := upstream.Subprotocol(); protocol != "" {
		rctx.Response.Header.Set(_headerWSProtocol, protocol)
	}

	// The client may leave before it is upgraded: relay never runs then.
	// The end of the request ends the goroutine.
	finished := rctx.Finished()
	go func() {
		<-finished
		_ = upstream.Close()
	}()
}

// dial returns the websocket of the upstream. When it fails, the client is
// answered what the upstream did, 502 when it did not.
func (p *WSReverseProxy) dial(ctx szhttp.Context,
	rctx *app.RequestContext) (*websocket.Conn, error) {
	target := wsURL(b2s(JoinURLPath(&rctx.Request, p.target)))

	conn, resp, err := p.dialer.DialContext(ctx.Context(), target,
		forwardHeader(ctx))
	if err == nil {
		return conn, nil
	}

	rctx.SetHijackHandler(nil)
	rctx.Response.Reset()

	if resp == nil {
		_ = szhttp.BadGateway(ctx)
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	copyRefusal(rctx, resp)

	return nil, err
}

// copyRefusal answers rctx resp, what the upstream refused the handshake
// with; the dialer keeps the first bytes of its body only.
func copyRefusal(rctx *app.RequestContext, resp *http.Response) {
	removeHopHeaders(resp.Header)
	resp.Header.Del("Content-Length")

	for k, vs := range resp.Header {
		for _, v := range vs {
			rctx.Response.Header.Add(k, v)
		}
	}

	body, _ := io.ReadAll(resp.Body)
	rctx.Response.SetStatusCode(resp.StatusCode)
	rctx.Response.SetBody(body)
}

// wsURL the websocket URL of the http(s) URL u: ws for http, wss for
// https, the schemes the dialer takes.
func wsURL(u string) string {
	if rest, ok := strings.CutPrefix(u, _https); ok {
		return "wss://" + rest
	}

	if rest, ok := strings.CutPrefix(u, _http); ok {
		return "ws://" + rest
	}

	return u
}
