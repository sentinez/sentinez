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

package szbytestr

import (
	"github.com/sentinez/common/szdef/code"
	"github.com/sentinez/core/szhttp/httpconst"
)

var (
	DefaultServerName = []byte(code.Name)
	DefaultUserAgent  = []byte(code.BaseName)
)

var (
	AccessDenied        = []byte("Access denied")
	InternalServerError = []byte("Internal server error")
	NotFound            = []byte("Not found")
	TooManyRequests     = []byte("Too many requests")
	BadRequest          = []byte("Bad request")
	MisdirectedRequest  = []byte("Misdirected request")
	BadGateway          = []byte("Bad gateway")
	RequestTimeout      = []byte("Request timeout")
	LoopDetected        = []byte("Loop detected")
	HitCache            = []byte(httpconst.ValueHitCache)
	MethodNotAllowed    = []byte(httpconst.ValueMethodNotAllowed)
)

var (
	HeaderContentType      = []byte(httpconst.HeaderContentType)
	HeaderXForwardedFor    = []byte(httpconst.HeaderXForwardedFor)
	HeaderXForwardedPrefix = []byte(httpconst.HeaderXForwardedPrefix)
	HeaderServer           = []byte(httpconst.HeaderServer)
	HeaderTransferEncoding = []byte(httpconst.HeaderTransferEncoding)
	HeaderXRealIP          = []byte(httpconst.HeaderXRealIP)
	HeaderUserAgent        = []byte(httpconst.HeaderUserAgent)
	HeaderCacheControl     = []byte(httpconst.HeaderCacheControl)
	HeaderUpgrade          = []byte(httpconst.HeaderUpgrade)
	HeaderXCache           = []byte(httpconst.HeaderXCache)
	HeaderAcceptEncoding   = []byte(httpconst.HeaderAcceptEncoding)
	HeaderAltSvc           = []byte(httpconst.HeaderAltSvc)
	HeaderSetCookie        = []byte(httpconst.HeaderSetCookie)
	HeaderETag             = []byte(httpconst.HeaderETag)
	HeaderIfNoneMatch      = []byte(httpconst.HeaderIfNoneMatch)
	HeaderContentLength    = []byte(httpconst.HeaderContentLength)
	HeaderAllow            = []byte(httpconst.HeaderAllow)
	HeaderXContentTypeOpts = []byte(httpconst.HeaderXContentTypeOpts)
	HeaderCookie           = []byte(httpconst.HeaderCookie)
	HeaderAuthorization    = []byte(httpconst.HeaderAuthorization)
	HeaderProxyAuth        = []byte(httpconst.HeaderProxyAuth)
	HeaderLocation         = []byte(httpconst.HeaderLocation)
	HeaderRetryAfter       = []byte(httpconst.HeaderRetryAfter)
	HeaderXQueuePosition   = []byte(httpconst.HeaderXQueuePosition)
	HeaderHost             = []byte(httpconst.HeaderHost)

	ValueAppJSON   = []byte(httpconst.ValueAppJSON)
	ValueTextPlain = []byte(httpconst.ValueTextPlain)
	ValueTextHTML  = []byte(httpconst.ValueTextHTML)
	ValueNoSniff   = []byte(httpconst.ValueNoSniff)
	ValueNoStore   = []byte(httpconst.ValueNoStore)

	ValueCacheImmutable = []byte(httpconst.ValueCacheImmutable)
	ValueCachePrivate   = []byte(httpconst.ValueCachePrivate)

	ValueAllowGetHead = []byte(httpconst.ValueAllowGetHead)

	PathSystemPrefix = []byte(httpconst.PathSystemPrefix)
)
