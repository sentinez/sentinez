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

package szhttp

import (
	"context"
	"crypto/tls"
	"time"
)

// Request the request of a context. The []byte its getters return (Host,
// Path, Header, ...) may be the buffers of the request itself, not a
// copy: they are read only, valid while the request is.
type Request interface {
	Context() context.Context
	Headers() map[string][][]byte
	Queries() map[string][][]byte
	Query(k []byte) []byte
	QueryStr() []byte
	Header(k []byte) []byte
	// HeaderValues every value of the header k, one by line of the
	// request, where Header gives the first. Valid until the next call of
	// HeaderValues or QueryValues.
	HeaderValues(k []byte) [][]byte
	// QueryValues every value of the query parameter k, where Query gives
	// the first; a pair that is not a valid encoding is kept as is. Valid
	// as HeaderValues.
	QueryValues(k []byte) [][]byte
	// HasHeader reports whether the request has the header k, its name
	// in any case, without building Headers.
	HasHeader(k []byte) bool
	// HasQuery reports whether the request has the query parameter k, as
	// Queries gives it, without building Queries.
	HasQuery(k []byte) bool
	// Path the path of the request, decoded, its repeated slashes
	// collapsed: what the rules and the routes match.
	Path() []byte
	// EscapedPath the path of the request percent-encoded, as it is sent
	// upstream: the form SetPath takes.
	EscapedPath() []byte
	URI() []byte
	Body() []byte
	// HasBody reports whether the request has a body, reading a byte of
	// it at most, which Body and the upstream still get.
	HasBody() bool
	JA4() string
	TLS() bool
	// ServerName is the name the client asked for in the TLS handshake
	// (SNI), "" without TLS or SNI.
	ServerName() string
	// TLSGroup is the key exchange group the TLS handshake of the
	// connection chose, 0 without TLS (see TLSGroupName, IsPostQuantum).
	TLSGroup() tls.CurveID
	Method() []byte
	Host() []byte
	StatusCode() int
	// ResponseSize the body bytes of the response sent to the client so
	// far.
	ResponseSize() int64
	Protocol() string
	Scheme() string
	RemoteAddr() []byte
	RequestIP() []byte
	RequestTime() time.Time
	SetHeader(key, value []byte)
	SetQuery(key []byte, values ...[]byte)
	// SetPath sets the path sent upstream to p, percent-encoded (as
	// EscapedPath gives it): an escape the client sent, such as %2F,
	// stays one.
	SetPath(p []byte)
	SetURI(u []byte)
	// SetBody copies b: the caller may reuse it (e.g. a cached body)
	// once SetBody returns.
	SetBody(b []byte)
	SetStatusCode(code int)
	SetHost(h []byte)
}

type ResponseWriter interface {
	// ResponseHeader the response headers, in a map of its own: the map
	// may be written, the names and the values point into the response: they
	// may not be written, nor kept after the request.
	ResponseHeader() map[string][][]byte
	// ResponseBody the body written once CaptureResponse was called:
	// proxied from the upstream or set by SetBody; nil without it, or when
	// the body is too large to keep.
	ResponseBody() []byte
	// CaptureResponse makes ResponseBody keep the body written from now
	// on, for the stages reading it (the CDN cache, the WAF). Without it
	// the body only goes to the client: most requests never read it.
	CaptureResponse()
	// HoldResponse holds the response written from now on instead of
	// sending it, for a stage to inspect it before the client gets it
	// (the WAF): decide is called with its status once the status and the
	// headers are written, and says what becomes of it (Hold). Only a
	// response nothing of which was sent yet can be held.
	HoldResponse(decide func(status int) Hold)
	// OnResponseHeader calls fn with the final status right before it
	// and the headers are sent, once, while fn may still change the
	// headers (the client and a stage reading ResponseHeader afterwards
	// then see the same ones). An engine sending the response only once
	// the handler returned (Hertz) never calls it: the stage sets the
	// headers after next instead, when fn did not run: chains.BeforeResponse
	// does both.
	OnResponseHeader(fn func(status int))
	// ReleaseResponse sends what is held, and stops holding.
	ReleaseResponse() error
	// DropResponse drops what is held, and stops holding: the stage
	// answers instead. It reports false when part of the response was
	// sent already, so it cannot be dropped any more.
	DropResponse() bool

	SetResponseHeader(key, value []byte)
	AddResponseHeader(key, value []byte)
	ResetResponse()

	// Respond writes body, of contentType, as the response: the context
	// copies it, so body may be reused once Respond returns. String, JSON
	// and HTML answer with their content type.
	Respond(statusCode int, contentType, body []byte) error
	File(path string) error
	Flush() error
}

// Hold what becomes of a held response, once its status and headers are
// written (ResponseWriter.HoldResponse).
type Hold int

const (
	// HoldBody keeps holding it: its body too, until ReleaseResponse or
	// DropResponse. A body too large to hold (as ResponseBody) is sent
	// once it outgrows it, as HoldRelease.
	HoldBody Hold = iota + 1
	// HoldRelease sends its status and headers, and streams its body.
	HoldRelease
	// HoldDrop drops it, nothing of it is sent: the stage answers
	// instead, once DropResponse is called.
	HoldDrop
)

type RequestContext interface {
	RequestId() string
	SetRequestId(id string)

	ResourceId() string
	SetResourceId(id string)

	TenantId() string
	SetTenantId(id string)

	// BodyLimit is how much of the request body Body reads, at most: the
	// first BodyLimit bytes; 0 = the default of the implementation.
	BodyLimit() int64
	// SetBodyLimit sets BodyLimit, before the first Body of the request.
	SetBodyLimit(n int64)

	// Varied whether the edge changed the request, or answered it, by
	// what the request received does not tell: a script did. Its response
	// is not to be given to another request.
	Varied() bool
	// SetVaried sets Varied.
	SetVaried(v bool)

	// Scope what the host resolved the request to, for the stages after
	// the one that did, of a type only the host knows; nil until SetScope.
	Scope() any
	// SetScope sets Scope.
	SetScope(v any)
}

type Context interface {
	RequestContext
	Request
	ResponseWriter
	Unwrap() any
	// X the data the host keeps with the request, of a type only the host
	// knows; nil for none.
	X() any

	VisitRequestHeaders(visitor func(k, v []byte))
	VisitResponseHeaders(visitor func(k, v []byte))
}

type RequestHandler func(Context) error
