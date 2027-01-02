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

// Package econtext reads the edge data a request carries in the X slot of
// its szhttp.Context: the namespace, the rules it matched, its upstream
// and the headers the edge set on it.
package econtext

import (
	"net/textproto"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// _setHeadersHint presizes ContextExtra.SetHeaders: a route sets a few.
const _setHeadersHint = 4

// Extra the edge data of the request of ctx; nil for a context built
// without it, which the edge never serves. Its getters are nil-safe.
func Extra(ctx szhttp.Context) *edgepb.ContextExtra {
	x, _ := ctx.X().(*edgepb.ContextExtra)

	return x
}

// SetUpstreamHeader sets the request header key, sent to the upstream, to
// value, and records it in the SetHeaders of Extra, if any, for the
// egress log. CDN-Loop is left as it is: a setting or a script changing it
// would hide from the edge that its upstream is itself.
func SetUpstreamHeader(ctx szhttp.Context, key, value string) {
	if strings.EqualFold(key, httpconst.HeaderCDNLoop) {
		return
	}

	ctx.SetHeader(bytesconv.S2b(key), bytesconv.S2b(value))
	recordHeader(ctx, key, value)
}

// SharedHeader a request header of the same value on every request, built
// once (NewSharedHeader): setting it does not allocate on the contexts
// that keep its value as is. Read only.
type SharedHeader struct {
	// name as given, recorded; key the canonical one, set.
	name   string
	key    string
	values []string
}

// sharedHeaderSetter a context keeping the values of a header as is, the
// key being canonical: httpx. Hertz copies them in the buffer of the
// request, which allocates none already.
type sharedHeaderSetter interface {
	SetSharedHeader(key string, values []string)
}

// NewSharedHeader the header name, any case, of value.
func NewSharedHeader(name, value string) SharedHeader {
	return SharedHeader{
		name:   name,
		key:    textproto.CanonicalMIMEHeaderKey(name),
		values: []string{value},
	}
}

// SetUpstream sets h on the request sent to the upstream, as
// SetUpstreamHeader does.
func (h SharedHeader) SetUpstream(ctx szhttp.Context) {
	shared, ok := ctx.(sharedHeaderSetter)
	if !ok || strings.EqualFold(h.key, httpconst.HeaderCDNLoop) {
		SetUpstreamHeader(ctx, h.name, h.values[0])
		return
	}

	shared.SetSharedHeader(h.key, h.values)
	recordHeader(ctx, h.name, h.values[0])
}

// recordHeader records a header set in the SetHeaders of Extra, if any.
func recordHeader(ctx szhttp.Context, key, value string) {
	x := Extra(ctx)
	if x == nil {
		return
	}

	if x.SetHeaders == nil {
		x.SetHeaders = make(map[string]string, _setHeadersHint)
	}

	x.SetHeaders[key] = value
}
