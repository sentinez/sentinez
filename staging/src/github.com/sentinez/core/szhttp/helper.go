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
	"net/http"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
)

// ImmutableRequest is implemented by a request whose getters and header
// visitors return the bytes of immutable strings (net/http), not of
// buffers reused once the request is done (Hertz): what they return may
// be kept past it.
type ImmutableRequest interface {
	ImmutableRequest()
}

// Keep returns b, a value the getters of req returned, as a string that
// may be kept past the request, e.g. in an event exported later: b itself
// when req is an ImmutableRequest, else a copy.
func Keep(req Request, b []byte) string {
	if _, ok := req.(ImmutableRequest); ok {
		return bytesconv.B2s(b)
	}

	return string(b)
}

// Cookie returns the value of the named request cookie. The malformed ones
// are skipped, as http.Request.Cookies does: a site may set one.
func Cookie(req Request, name string) (string, bool) {
	header := bytesconv.B2s(req.Header(szbytestr.HeaderCookie))
	for pair := range strings.SplitSeq(header, ";") {
		key, _, _ := strings.Cut(pair, "=")
		if strings.Trim(key, " \t") != name {
			continue
		}

		if c, err := http.ParseCookie(pair); err == nil {
			return c[0].Value, true
		}
	}

	return "", false
}
