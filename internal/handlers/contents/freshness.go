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

package contents

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp/httpconst"
)

var errNoDate = errors.New("no date")

// _maxTTL is the longest a response is kept, whatever the origin says,
// and how long one without freshness information is kept.
const _maxTTL = time.Hour

// cacheControl the Cache-Control directives of a response the cache
// reads (RFC 9111 5.2.2).
type cacheControl struct {
	noStore, noCache, private bool
	public, mustRevalidate    bool

	// maxAge and sMaxAge are -1 when absent
	maxAge, sMaxAge time.Duration
}

// parseCacheControl the directives of values, the Cache-Control headers
// of a response. A qualified private="..." or no-cache="..." counts as
// the bare directive: the cache does not strip the fields they name.
func parseCacheControl(values [][]byte) cacheControl {
	cc := cacheControl{maxAge: -1, sMaxAge: -1}
	for _, v := range values {
		for len(v) > 0 {
			var d []byte
			d, v, _ = bytes.Cut(v, []byte{','})
			cc.set(bytes.TrimSpace(d))
		}
	}

	return cc
}

// set the directive d, "name" or "name=value".
func (cc *cacheControl) set(d []byte) {
	name, value, _ := bytes.Cut(d, []byte{'='})
	name = bytes.TrimSpace(name)

	switch {
	case equalFold(name, "no-store"):
		cc.noStore = true
	case equalFold(name, "no-cache"):
		cc.noCache = true
	case equalFold(name, "private"):
		cc.private = true
	case equalFold(name, "public"):
		cc.public = true
	case equalFold(name, "must-revalidate"):
		cc.mustRevalidate = true
	case equalFold(name, "max-age"):
		cc.maxAge = parseSeconds(value)
	case equalFold(name, "s-maxage"):
		cc.sMaxAge = parseSeconds(value)
	}
}

// shareable reports whether a response with cc may be kept by a shared
// cache, for a request with credentials (Authorization or Cookie) when
// credentialed is set (RFC 9111 3.5).
func (cc cacheControl) shareable(credentialed bool) bool {
	if cc.noStore || cc.noCache || cc.private {
		return false
	}

	return !credentialed || cc.public || cc.mustRevalidate ||
		cc.sMaxAge >= 0
}

// freshness how long a response with cc and headers stays fresh: its
// s-maxage, else its max-age, else its Expires less its Date, capped at
// _maxTTL; _maxTTL when it says nothing (RFC 9111 4.2.1). 0 is stale.
func freshness(cc cacheControl, headers map[string][][]byte,
	now time.Time) time.Duration {
	ttl := _maxTTL

	switch {
	case cc.sMaxAge >= 0:
		ttl = cc.sMaxAge
	case cc.maxAge >= 0:
		ttl = cc.maxAge
	case len(headers[httpconst.HeaderExpires]) > 0:
		ttl = expiresIn(headers, now)
	}

	return max(min(ttl, _maxTTL), 0)
}

// expiresIn the time from the Date of headers, else now, to their
// Expires; 0 for an Expires that is not a date, which means already
// expired (RFC 9111 5.3).
func expiresIn(headers map[string][][]byte, now time.Time) time.Duration {
	expires, err := parseDate(headers[httpconst.HeaderExpires])
	if err != nil {
		return 0
	}

	if date, err := parseDate(headers[httpconst.HeaderDate]); err == nil {
		now = date
	}

	return expires.Sub(now)
}

// parseDate the first of values, an HTTP date.
func parseDate(values [][]byte) (time.Time, error) {
	if len(values) == 0 {
		return time.Time{}, errNoDate
	}

	return http.ParseTime(bytesconv.B2s(values[0]))
}

// parseSeconds a delta-seconds value, quoted or not; 0 (stale) for one
// that is not a number.
func parseSeconds(v []byte) time.Duration {
	v = bytes.Trim(bytes.TrimSpace(v), `"`)

	n, err := strconv.ParseInt(bytesconv.B2s(v), 10, 64)
	if err != nil || n < 0 {
		return 0
	}

	// capped before the product, which would overflow
	if n > int64(_maxTTL/time.Second) {
		return _maxTTL
	}

	return time.Duration(n) * time.Second
}

// variesOnlyOnEncoding reports whether the Vary headers of a response
// name nothing but Accept-Encoding, already part of the cache key: a
// response that varies on anything else is not kept.
func variesOnlyOnEncoding(values [][]byte) bool {
	for _, v := range values {
		for len(v) > 0 {
			var field []byte
			field, v, _ = bytes.Cut(v, []byte{','})

			field = bytes.TrimSpace(field)
			if len(field) > 0 &&
				!equalFold(field, httpconst.HeaderAcceptEncoding) {
				return false
			}
		}
	}

	return true
}

// equalFold reports whether b is s whatever its case.
func equalFold(b []byte, s string) bool {
	return bytes.EqualFold(b, bytesconv.S2b(s))
}
