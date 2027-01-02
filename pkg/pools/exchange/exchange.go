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

// Package exchange pools the Exchange the edge hands the Lua hooks of a
// stage, per request hooked.
package exchange

import (
	"io"
	"slices"
	"strings"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/variable"
	scriptex "github.com/sentinez/defense/szscript/exchange"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
)

var (
	_ io.Closer         = (*Exchange)(nil)
	_ scriptex.Exchange = (*Exchange)(nil)

	_pool = szsync.NewPool[Exchange]()
)

// Exchange the request of a hook, released on Close: the headers it sets
// are validated, and the ones sent upstream are recorded for the egress
// log.
type Exchange struct {
	szhttp.Context
	// set the response headers set, in order (RestoreResponseHeaders).
	set []header
}

// header a response header a hook set.
type header struct {
	key, value string
}

// Acquire returns an Exchange of the pool on ctx.
func Acquire(ctx szhttp.Context) *Exchange {
	e := _pool.Get()
	e.Context = ctx

	return e
}

// Release resets obj and puts it back in the pool.
func Release(obj *Exchange) {
	obj.Context = nil
	clear(obj.set)
	obj.set = obj.set[:0]
	_pool.Put(obj)
}

// Close releases e to the pool.
func (e *Exchange) Close() error {
	Release(e)

	return nil
}

// SetHeader sets a header of the request sent upstream, whose response is
// then the one of this request only (szhttp.Context.Varied).
func (e *Exchange) SetHeader(k, v string) {
	if variable.IsValidHeaderKey(k) {
		e.SetVaried(true)
		econtext.SetUpstreamHeader(e.Context, k, v)
	}
}

// String answers the request with body as plain text, ending it: the
// answer of this request only, as SetHeader.
func (e *Exchange) String(status int, body []byte) error {
	e.SetVaried(true)

	return szhttp.String(e.Context, status, body)
}

// SetResponseHeader sets a header of the response, which is then the one of
// this request only, as SetHeader.
func (e *Exchange) SetResponseHeader(k, v string) {
	if !variable.IsValidHeaderKey(k) {
		return
	}

	e.SetVaried(true)
	e.set = append(e.set, header{key: k, value: v})
	e.Context.SetResponseHeader([]byte(k), []byte(v))
}

// RestoreResponseHeaders sets the headers of SetResponseHeader the response
// has no more: on Hertz, the response of the upstream replaces the one the
// hooks before it set headers on. One the response has is left as is, a
// later stage or the upstream having set it. Once the response was sent, as
// on the other engines, they are all there.
func (e *Exchange) RestoreResponseHeaders() {
	// the last value of a header set twice first: it is the one to keep
	for _, h := range slices.Backward(e.set) {
		if !e.hasResponseHeader(h.key) {
			e.Context.SetResponseHeader([]byte(h.key), []byte(h.value))
		}
	}
}

// hasResponseHeader reports whether the response has the header key, in any
// case.
func (e *Exchange) hasResponseHeader(key string) bool {
	found := false
	e.VisitResponseHeaders(func(k, _ []byte) {
		found = found || strings.EqualFold(bytesconv.B2s(k), key)
	})

	return found
}

// Log writes a line of log.debug or log.info of a script, with the id of
// the request. msg is quoted: what it repeats of the request, e.g. its path,
// writes no line of its own.
func (e *Exchange) Log(level scriptex.Level, script, msg string) {
	rid := e.RequestId()
	if level == scriptex.LevelDebug {
		szlog.Debugf("script: request %s: %s: %q", rid, script, msg)

		return
	}

	szlog.Infof("script: request %s: %s: %q", rid, script, msg)
}
