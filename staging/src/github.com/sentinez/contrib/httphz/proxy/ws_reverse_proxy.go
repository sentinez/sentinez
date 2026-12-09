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
	"crypto/tls"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/gorilla/websocket"
	"github.com/hertz-contrib/reverseproxy"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/pkg/szlog"
)

// the prefixes of the targets wsURL maps to ws schemes
const (
	_https = httpconst.SchemeSecure + "://"
	_http  = httpconst.SchemeInsecure + "://"
)

// NewWSReverseProxy a proxy of the websockets to target ("http://host" or
// "https://host"), dialing as websocket.DefaultDialer does, an https one
// with tlsConfig (nil: the defaults).
func NewWSReverseProxy(target string,
	tlsConfig *tls.Config) *WSReverseProxy {
	dialer := *websocket.DefaultDialer
	dialer.TLSClientConfig = tlsConfig

	return &WSReverseProxy{target: target, dialer: &dialer}
}

type WSReverseProxy struct {
	target string
	dialer *websocket.Dialer
}

// Serve dials the upstream with the request URI the HTTP proxy sends:
// the path as the client escaped it, and the query.
func (p *WSReverseProxy) Serve(ctx szhttp.Context) {
	// TODO: forward custom header of sentine-edge

	rctx, ok := ctx.Unwrap().(*app.RequestContext)
	if !ok {
		_ = szhttp.String(ctx, http.StatusInternalServerError,
			szbytestr.InternalServerError)

		szlog.Errorf("request context not supported")

		return
	}

	target := wsURL(b2s(JoinURLPath(&rctx.Request, p.target)))
	wsReverseProxy := reverseproxy.NewWSReverseProxy(target,
		reverseproxy.WithDialer(p.dialer))
	wsReverseProxy.ServeHTTP(ctx.Context(), rctx)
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
