// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package proxyhz

import (
	"net/http"
	"strings"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

const _headerXForwardedProto = "X-Forwarded-Proto"

// _hopHeaders the headers of one connection, not of the request (RFC 9110,
// 7.6.1), besides those Connection names.
var _hopHeaders = [...]string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// _handshakeHeaders the ones the dialer writes itself, and the length of a
// body a handshake has none of.
var _handshakeHeaders = [...]string{
	"Sec-Websocket-Key", "Sec-Websocket-Version",
	"Sec-Websocket-Extensions", "Content-Length",
}

// forwardHeader the headers of the handshake sent to the upstream: those of
// the request, the ones the edge set included, but the ones of its
// connection; the peer is appended to X-Forwarded-For, as the HTTP proxy
// does.
func forwardHeader(ctx szhttp.Context) http.Header {
	header := make(http.Header)
	ctx.VisitRequestHeaders(func(k, v []byte) {
		header.Add(string(k), string(v))
	})

	removeHopHeaders(header)
	for _, k := range _handshakeHeaders {
		header.Del(k)
	}

	// the dialer sends it as the Host of the request
	header.Set("Host", string(ctx.Host()))

	peer := string(szhttp.StripPort(ctx.RemoteAddr()))
	if prior := header.Values(httpconst.HeaderXForwardedFor); len(prior) > 0 {
		peer = strings.Join(prior, ", ") + ", " + peer
	}
	header.Set(httpconst.HeaderXForwardedFor, peer)

	if !edgeSets(ctx, _headerXForwardedProto) {
		header.Set(_headerXForwardedProto, ctx.Scheme())
	}

	return header
}

// edgeSets reports whether the edge set the header name of the request
// (ContextExtra.SetHeaders): it is not the one of the client.
func edgeSets(ctx szhttp.Context, name string) bool {
	x, _ := ctx.X().(*edgepb.ContextExtra)
	for k := range x.GetSetHeaders() {
		if strings.EqualFold(k, name) {
			return true
		}
	}

	return false
}

// removeHopHeaders removes from h the headers of its connection.
func removeHopHeaders(h http.Header) {
	for _, line := range h.Values("Connection") {
		for name := range strings.SplitSeq(line, ",") {
			h.Del(strings.TrimSpace(name))
		}
	}

	for _, name := range _hopHeaders {
		h.Del(name)
	}
}
