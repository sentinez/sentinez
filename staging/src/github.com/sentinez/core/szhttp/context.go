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
	"io"
	"time"

	"github.com/a-h/templ"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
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
	Path() []byte
	URI() []byte
	Body() []byte
	JA4() string
	TLS() bool
	// ServerName is the name the client asked for in the TLS handshake
	// (SNI), "" without TLS or SNI.
	ServerName() string
	Method() []byte
	Host() []byte
	StatusCode() int
	Protocol() string
	Scheme() string
	RemoteAddr() []byte
	RequestIP() []byte
	RequestTime() time.Time
	SetHeader(key, value []byte)
	SetQuery(key []byte, values ...[]byte)
	SetPath(p []byte)
	SetURI(u []byte)
	// SetBody copies b: the caller may reuse it (e.g. a cached body)
	// once SetBody returns.
	SetBody(b []byte)
	SetStatusCode(code int)
	SetHost(h []byte)
}

type ResponseWriter interface {
	ResponseHeader() map[string][][]byte
	ResponseBody() []byte

	SetResponseHeader(key, value []byte)
	AddResponseHeader(key, value []byte)
	ResetResponse()

	String(statusCode int, msg []byte) error
	JSON(statusCode int, body []byte) error
	File(path string) error
	Flush() error
	Copy(src io.Reader) error
}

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
}

type Context interface {
	RequestContext
	Request
	ResponseWriter
	Unwrap() any
	X() *edgepb.ContextExtra

	Render(statusCode int, component templ.Component) error
	RequestBodyStream() io.Reader
	VisitRequestHeaders(visitor func(k, v []byte))
	VisitResponseHeaders(visitor func(k, v []byte))
}

type RequestHandler func(Context) error
