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

package httpconst

const (
	HeaderServer           = "Server"
	HeaderXRequestId       = "X-Request-Id"
	HeaderXForwardedPrefix = "X-Forwarded-Prefix"
	HeaderContentType      = "Content-Type"
	HeaderUpgrade          = "Upgrade"
	HeaderConnection       = "Connection"
	HeaderUserAgent        = "User-Agent"
	HeaderXForwardedFor    = "X-Forwarded-For"
	HeaderXRealIP          = "X-Real-IP"
	HeaderXCache           = "X-Cache"
	HeaderCacheControl     = "Cache-Control"
	HeaderTransferEncoding = "Transfer-Encoding"
	HeaderAcceptEncoding   = "Accept-Encoding"
	HeaderAltSvc           = "Alt-Svc"
	HeaderSetCookie        = "Set-Cookie"
	HeaderCookie           = "Cookie"
	HeaderAuthorization    = "Authorization"
	HeaderProxyAuth        = "Proxy-Authorization"
	HeaderLocation         = "Location"
	HeaderETag             = "ETag"
	HeaderIfNoneMatch      = "If-None-Match"
	HeaderContentLength    = "Content-Length"
	HeaderAllow            = "Allow"
	HeaderXContentTypeOpts = "X-Content-Type-Options"
	HeaderVary             = "Vary"
	HeaderExpires          = "Expires"
	HeaderDate             = "Date"
	HeaderRetryAfter       = "Retry-After"
	HeaderXQueuePosition   = "X-Queue-Position"
	HeaderHost             = "Host"
	HeaderTrailer          = "Trailer"
	// HeaderCDNLoop the proxies a request went through (RFC 8586).
	HeaderCDNLoop = "CDN-Loop"

	ValueNotFound            = "Not found"
	ValueInternalServerError = "Internal server error"
	ValueAccessDenied        = "Access denied"
	ValueMethodNotAllowed    = "Method not allowed"
	ValueTextPlain           = "text/plain; charset=utf-8"
	ValueTextHTML            = "text/html; charset=utf-8"
	ValueAppJSON             = "application/json; charset=utf-8"
	ValueNoSniff             = "nosniff"
	ValueAllowGetHead        = "GET, HEAD"
	ValueNoStore             = "no-store"
	ValueCacheImmutable      = "public, max-age=3600, immutable"
	ValueCachePrivate        = "private, max-age=3600, immutable"
	ValueHitCache            = "HIT"
	ValueWebsocket           = "websocket"

	SchemeSecure   = "https"
	SchemeInsecure = "http"

	// PathSystemPrefix is reserved for the paths the edge answers itself
	// (public images, challenge); they are never cached.
	PathSystemPrefix = "/.sentinez/"
)

// SystemPath returns the system path name under PathSystemPrefix.
func SystemPath(name string) string {
	return PathSystemPrefix + name
}
