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
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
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
// egress log.
func SetUpstreamHeader(ctx szhttp.Context, key, value string) {
	ctx.SetHeader(bytesconv.S2b(key), bytesconv.S2b(value))

	x := Extra(ctx)
	if x == nil {
		return
	}

	if x.SetHeaders == nil {
		x.SetHeaders = make(map[string]string, _setHeadersHint)
	}

	x.SetHeaders[key] = value
}
