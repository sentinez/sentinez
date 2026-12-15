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

package render

import (
	"strconv"

	"github.com/a-h/templ"
	"github.com/sentinez/contrib/pkg/bytesconv"
)

// The markers the pages are compiled with: text no page holds otherwise.
const (
	_markRequestId = "sz-mark-request-id"
	_markChallenge = "sz-mark-challenge"
	_markAction    = "sz-mark-action"
	_markMessage   = "sz-mark-message"
	// _markDifficulty renders as the only number of its kind in the page,
	// and so do _markPosition and _markRefresh
	_markDifficulty = -918273645
	_markPosition   = -918273644
	_markRefresh    = -918273643
)

// The pages rendered once, at init: a request only fills their holes.
var (
	_badRequest      = mustCompileError(BadRequest)
	_forbidden       = mustCompileError(Forbidden)
	_notFound        = mustCompileError(NotFound)
	_tooManyRequests = mustCompileError(TooManyRequests)
	_internalError   = mustCompileError(InternalError)
	_challenge       = MustCompile(
		Challenge(_markRequestId, _markChallenge, _markDifficulty,
			_markAction),
		_markRequestId, _markChallenge,
		strconv.Itoa(_markDifficulty), _markAction,
	)
	_waitingRoom = MustCompile(
		WaitingRoom(_markRequestId, _markMessage, _markPosition,
			_markRefresh),
		_markRequestId, _markMessage,
		strconv.Itoa(_markPosition), strconv.Itoa(_markRefresh),
	)
)

// AppendBadRequest appends the 400 page of the request requestId to dst.
func AppendBadRequest(dst []byte, requestId string) []byte {
	return _badRequest.Append(dst, requestId)
}

// AppendForbidden appends the 403 page of the request requestId to dst.
func AppendForbidden(dst []byte, requestId string) []byte {
	return _forbidden.Append(dst, requestId)
}

// AppendNotFound appends the 404 page of the request requestId to dst.
func AppendNotFound(dst []byte, requestId string) []byte {
	return _notFound.Append(dst, requestId)
}

// AppendTooManyRequests appends the 429 page of the request requestId to
// dst.
func AppendTooManyRequests(dst []byte, requestId string) []byte {
	return _tooManyRequests.Append(dst, requestId)
}

// AppendInternalError appends the 500 page of the request requestId to
// dst.
func AppendInternalError(dst []byte, requestId string) []byte {
	return _internalError.Append(dst, requestId)
}

// AppendChallenge appends the page of Challenge to dst: the same bytes,
// without rendering it.
func AppendChallenge(
	dst []byte,
	requestId, challenge string,
	difficulty int,
	action string,
) []byte {
	return _challenge.Append(dst, requestId, challenge,
		strconv.Itoa(difficulty), string(templ.URL(action)))
}

// AppendWaitingRoom appends the page of WaitingRoom to dst: the same
// bytes, without rendering it.
func AppendWaitingRoom(
	dst []byte,
	requestId, message string,
	position, refreshSeconds int,
) []byte {
	var pos, refresh [20]byte

	return _waitingRoom.Append(dst, requestId, message,
		itoa(&pos, position), itoa(&refresh, refreshSeconds))
}

// itoa formats n in num, and returns it as a string sharing the bytes of
// num: strconv.Itoa allocates from 100 on. The string lives no longer than
// num, so only for a value Append copies at once.
func itoa(num *[20]byte, n int) string {
	return bytesconv.B2s(strconv.AppendInt(num[:0], int64(n), 10))
}

// mustCompileError compiles the error page of page, the request id its
// only value.
func mustCompileError(page func(requestId string) templ.Component) *Page {
	return MustCompile(page(_markRequestId), _markRequestId)
}
