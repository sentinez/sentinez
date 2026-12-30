// Copyright 2025 Duc-Hung Ho.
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

package szhttp

import (
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/internal/render"
	"github.com/sentinez/core/szbytestr"
)

const (
	// _pageBufSize fits the error pages, and the challenge page
	_pageBufSize = 16 << 10
	// _maxPageBufSize the largest buffer put back in _pageBufs
	_maxPageBufSize = 64 << 10
)

// _pageBufs the buffers the pages are written from: the context copies
// what it writes.
var _pageBufs = szsync.NewPoolCtr(func() *[]byte {
	buf := make([]byte, 0, _pageBufSize)
	return &buf
})

// String answers msg as plain text.
func String(ctx Context, statusCode int, msg []byte) error {
	return ctx.Respond(statusCode, szbytestr.ValueTextPlain, msg)
}

// JSON answers body, JSON already, as is.
func JSON(ctx Context, statusCode int, body []byte) error {
	return ctx.Respond(statusCode, szbytestr.ValueAppJSON, body)
}

// HTML answers body, an HTML page, as is.
func HTML(ctx Context, statusCode int, body []byte) error {
	return ctx.Respond(statusCode, szbytestr.ValueTextHTML, body)
}

// ForbiddenPage returns the HTML 403 page for the request requestId.
func ForbiddenPage(requestId string) templ.Component {
	return render.Forbidden(requestId)
}

func Forbidden(ctx Context) error {
	return renderPage(ctx, http.StatusForbidden, render.AppendForbidden)
}

// MisdirectedRequest answers 421: the connection was not made for the host
// of the request (RFC 9110, 15.5.20), so the client retries it on a new
// one, made for that host.
func MisdirectedRequest(ctx Context) error {
	return String(ctx, http.StatusMisdirectedRequest,
		szbytestr.MisdirectedRequest)
}

// BadGateway answers 502: the edge has no way to the upstream of the
// request.
func BadGateway(ctx Context) error {
	return String(ctx, http.StatusBadGateway, szbytestr.BadGateway)
}

func BadRequest(ctx Context) error {
	return renderPage(ctx, http.StatusBadRequest, render.AppendBadRequest)
}

func InternalServerError(ctx Context) error {
	return renderPage(ctx, http.StatusInternalServerError,
		render.AppendInternalError)
}

func NotFound(ctx Context) error {
	return renderPage(ctx, http.StatusNotFound, render.AppendNotFound)
}

func TooManyRequests(ctx Context) error {
	return renderPage(ctx, http.StatusTooManyRequests,
		render.AppendTooManyRequests)
}

// ErrorPage answers status with its page: the HTML page of the status
// when there is one, else its text.
func ErrorPage(ctx Context, status int) error {
	switch status {
	case http.StatusBadRequest:
		return BadRequest(ctx)
	case http.StatusForbidden:
		return Forbidden(ctx)
	case http.StatusNotFound:
		return NotFound(ctx)
	case http.StatusTooManyRequests:
		return TooManyRequests(ctx)
	case http.StatusInternalServerError:
		return InternalServerError(ctx)
	}

	return String(ctx, status, []byte(http.StatusText(status)))
}

// Challenge writes the proof-of-work page: the client solves challenge at
// difficulty (see szcrypto/pow) and posts the nonce to action.
func Challenge(
	ctx Context, challenge string, difficulty int, action string,
) error {
	ctx.SetResponseHeader(szbytestr.HeaderCacheControl, szbytestr.ValueNoStore)

	buf := _pageBufs.Get()
	defer putPageBuf(buf)

	*buf = render.AppendChallenge((*buf)[:0], ctx.RequestId(), challenge,
		difficulty, action)

	return HTML(ctx, http.StatusForbidden, *buf)
}

// WaitingRoom writes the page of a visitor waiting its turn, at position
// in the line: 503, the page polling itself every refreshSeconds, as
// Retry-After tells a client that reads no page. X-Queue-Position holds
// the position, for the poll of the page to read without the body.
func WaitingRoom(
	ctx Context, message string, position, refreshSeconds int,
) error {
	ctx.SetResponseHeader(szbytestr.HeaderCacheControl, szbytestr.ValueNoStore)
	ctx.SetResponseHeader(szbytestr.HeaderRetryAfter,
		strconv.AppendInt(nil, int64(refreshSeconds), 10))
	ctx.SetResponseHeader(szbytestr.HeaderXQueuePosition,
		strconv.AppendInt(nil, int64(position), 10))

	buf := _pageBufs.Get()
	defer putPageBuf(buf)

	*buf = render.AppendWaitingRoom((*buf)[:0], ctx.RequestId(), message,
		position, refreshSeconds)

	return HTML(ctx, http.StatusServiceUnavailable, *buf)
}

// renderPage writes the HTML error page of the request, appended by page:
// the pages are rendered once, a request only fills in its id.
func renderPage(
	ctx Context,
	statusCode int,
	page func(dst []byte, requestId string) []byte,
) error {
	buf := _pageBufs.Get()
	defer putPageBuf(buf)

	*buf = page((*buf)[:0], ctx.RequestId())

	return HTML(ctx, statusCode, *buf)
}

// putPageBuf puts buf back in _pageBufs, unless it grew too large to keep.
func putPageBuf(buf *[]byte) {
	if cap(*buf) > _maxPageBufSize {
		return
	}

	_pageBufs.Put(buf)
}
