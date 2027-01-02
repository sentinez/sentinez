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
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/client"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/hertz-contrib/reverseproxy"
	"github.com/sentinez/common/szsync"
	netstd "github.com/sentinez/contrib/httphz/net/std"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

var _ szhttp.ReverseProxy = (*ReverseProxy)(nil)

const (
	_hzHostClientName = "sentinez-edge-reverse-proxy"
	// _maxConnWait the default of WithMaxConnWait
	_maxConnWait = 5 * time.Second
)

// NewReverseProxy a proxy to target. Its clients send the path as
// JoinURLPath builds it, escaped (path normalizing off): an escape such as
// %2F reaches the upstream as is.
//
// nolint
func NewReverseProxy(target string,
	options ...Option) (szhttp.ReverseProxy, error) {

	option := defaultBuildOption()
	for _, opt := range options {
		opt.apply(option)
	}

	dialer := netstd.NewDialer(option.up)
	tlsClient, err := client.NewClient(
		client.WithTLSConfig(option.tlsConfig),
		// after the TLS config, which sets a dialer of its own
		client.WithDialer(dialer),
		client.WithName(_hzHostClientName),
		client.WithDisablePathNormalizing(true),
		client.WithMaxConnDuration(option.maxConnDuration),
		client.WithResponseBodyStream(true),
		client.WithDialTimeout(option.timeout),
		client.WithMaxConnsPerHost(option.maxConns),
		client.WithMaxConnWaitTimeout(option.maxConnWait),
	)
	if err != nil {
		return nil, fmt.Errorf("httpxdmz: new reverse proxy failed: %v", err)
	}

	plainClient, err := client.NewClient(
		client.WithDialer(dialer),
		client.WithResponseBodyStream(true),
		client.WithName(_hzHostClientName),
		client.WithDisablePathNormalizing(true),
		client.WithDialTimeout(option.timeout),
		client.WithMaxConnsPerHost(option.maxConns),
		client.WithMaxConnWaitTimeout(option.maxConnWait),
	)
	if err != nil {
		return nil, fmt.Errorf("httpxdmz: new reverse proxy failed: %v", err)
	}

	proxy := &ReverseProxy{
		tlsClient:   tlsClient,
		plainClient: plainClient,
		rPrxPool:    szsync.NewPool[reverseproxy.ReverseProxy](),
		ws:          NewWSReverseProxy(target, option.tlsConfig, option.up),
		target:      target,
	}

	return proxy, nil
}

type ReverseProxy struct {
	tlsClient   *client.Client
	plainClient *client.Client
	rPrxPool    *szsync.Pool[reverseproxy.ReverseProxy]
	ws          *WSReverseProxy
	target      string
}

// CloseIdleConnections implements szhttp.ReverseProxy. A websocket holds
// its own connection for its life, closed with it.
func (p *ReverseProxy) CloseIdleConnections() {
	p.tlsClient.CloseIdleConnections()
	p.plainClient.CloseIdleConnections()
}

func (p *ReverseProxy) Serve(ctx szhttp.Context) {

	upgrade := string(ctx.Header(szbytestr.HeaderUpgrade))
	if upgrade == "websocket" || upgrade == "WebSocket" {
		p.ws.Serve(ctx)
		return
	}

	r := p.rPrxPool.Get()
	defer p.rPrxPool.Put(r)

	r.Target = p.target

	if strings.HasPrefix(p.target, "https://") {
		r.SetDirector(func(req *protocol.Request) {
			req.SetRequestURI(b2s(JoinURLPath(req, p.target)))
			req.Header.SetHostBytes(req.URI().Host())
		})
		r.SetClient(p.tlsClient)
	} else {
		r.SetDirector(func(req *protocol.Request) {
			req.SetIsTLS(false)
			req.SetRequestURI(b2s(JoinURLPath(req, p.target)))
			req.Header.SetHostBytes(req.URI().Host())
		})
		r.SetClient(p.plainClient)
	}

	rc, ok := ctx.Unwrap().(*app.RequestContext)
	if !ok {
		ctx.SetStatusCode(http.StatusInternalServerError)
		return
	}

	forward(ctx, rc, r)
}

// forward sends the request of rc, the one of ctx, with r, and leaves the
// response, its body still to be streamed, in rc.
func forward(ctx szhttp.Context, rc *app.RequestContext,
	r *reverseproxy.ReverseProxy) {
	keepEdgeHeaders(ctx, rc)
	// the origin gets a body without a type as one, as the WAF read it
	rc.Request.Header.SetNoDefaultContentType(true)

	r.ServeHTTP(ctx.Context(), rc)
	streamBody(ctx.Context(), &rc.Response)
}

// _framing the headers Connection never names, though the edge did not set
// them: hertz keeps the length of the body and the host in them alone.
var _framing = map[string]string{
	httpconst.HeaderContentLength: "", "Host": "",
}

// keepEdgeHeaders takes the headers the edge set, and _framing, out of the
// Connection header of the request: the proxy removes the ones it names,
// which only the client may lose.
func keepEdgeHeaders(ctx szhttp.Context, rc *app.RequestContext) {
	header := &rc.Request.Header
	var lines []string
	for _, line := range header.PeekAll(httpconst.HeaderConnection) {
		lines = append(lines, string(line))
	}

	if len(lines) == 0 {
		return
	}

	value, named := szhttp.ConnectionWithout(lines, _framing)
	if named {
		lines = []string{value}
	}

	if x, ok := ctx.X().(*edgepb.ContextExtra); ok {
		v, set := szhttp.ConnectionWithout(lines, x.GetSetHeaders())
		if set {
			value, named = v, true
		}
	}

	if !named {
		return
	}

	header.Del(httpconst.HeaderConnection)
	if value != "" {
		header.Set(httpconst.HeaderConnection, value)
	}
}
