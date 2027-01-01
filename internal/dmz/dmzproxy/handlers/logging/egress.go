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

package logging

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/pkg/pools/egress"
)

// _unknownLength the content length of a response without
// Content-Length, e.g. a streamed one.
const _unknownLength = -1

// proxied reports whether the egress of the request whose edge data is x
// is to be logged: the router set the upstream it proxied the request
// to, and the egress logger is enabled.
func (l *Logging) proxied(x *edgepb.ContextExtra) bool {
	return x.GetUpstream() != "" && l.egress.V(szlog.LevelInfo.Int())
}

// newEgressEvent returns the event of the leg from the reverse proxy to
// the upstream of ctx, recorded by the router in x, the edge data of ctx:
// the request once proxied, and the answer of the origin.
func newEgressEvent(ctx szhttp.Context,
	x *edgepb.ContextExtra) *egress.EgressEvent {

	event := egress.Acquire()

	event.Id = ctx.RequestId()
	event.Upstream = x.GetUpstream()
	// exported after the request: KeepValue copies what does not outlive
	// it, and cuts what is too long
	event.Method = econtext.KeepValue(ctx, ctx.Method())
	event.Path = econtext.KeepValue(ctx, ctx.Path())
	event.Queries = econtext.KeepValue(ctx, ctx.QueryStr())
	event.Protocol = ctx.Protocol()
	event.Scheme = schemeOf(x.GetUpstream())
	event.Status = int32(ctx.StatusCode())
	event.ContentLength = _unknownLength
	ctx.VisitResponseHeaders(func(k, v []byte) {
		setContentHeader(ctx, event, k, v)
	})
	event.Headers = setHeadersOf(x)
	event.LatencyMicros = x.GetUpstreamLatencyMicros()
	event.Timestamp = x.GetUpstreamTimestamp()
	event.ResourceId = ctx.ResourceId()
	event.TenantId = ctx.TenantId()

	return event
}

// setHeadersOf the request headers the edge set for the upstream, recorded
// in x, as "Name: value" lines sorted by name, so the log is deterministic;
// without the credential ones, as the ingress event.
func setHeadersOf(x *edgepb.ContextExtra) string {
	set := x.GetSetHeaders()
	if len(set) == 0 {
		return ""
	}

	var buf [8]string
	names := slices.AppendSeq(buf[:0], maps.Keys(set))
	slices.Sort(names)

	size := 0
	for name, value := range set {
		size += len(name) + len(value) + _headerLineExtra
	}

	lines := headerLines{buf: make([]byte, 0, min(size, _maxHeadersBytes))}
	for _, name := range names {
		lines.add(bytesconv.S2b(name), bytesconv.S2b(set[name]))
	}

	return bytesconv.B2s(lines.bytes())
}

// setContentHeader sets the content type or length of event from the
// response header k of ctx, if it is one of them.
func setContentHeader(ctx szhttp.Context, event *egress.EgressEvent,
	k, v []byte) {

	switch {
	case bytes.EqualFold(k, szbytestr.HeaderContentType):
		event.ContentType = econtext.KeepValue(ctx, v)
	case bytes.EqualFold(k, szbytestr.HeaderContentLength):
		event.ContentLength = contentLength(v)
	}
}

// contentLength parses the Content-Length v, _unknownLength when invalid.
func contentLength(v []byte) int64 {
	n, err := bytesconv.ParseUint(v)
	if err != nil {
		return _unknownLength
	}

	return int64(n)
}

// schemeOf the scheme of upstream, an URL, e.g. http.
func schemeOf(upstream string) string {
	scheme, _, _ := strings.Cut(upstream, "://")

	return scheme
}
