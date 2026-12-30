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

package apiserverhdl

import (
	"net/http"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp/httpconst"
)

const (
	_headerOrigin = "Origin"

	_allowHeaders = httpconst.HeaderContentType + ",Accept," +
		httpconst.HeaderAuthorization
	_allowMethods = "GET,HEAD,POST,PUT,DELETE"
	_maxAge       = "86400"
)

// CORS allows Cross Origin Resource Sharing, with credentials, from the
// listed origins only (eg "https://console.example.com"). Any other origin
// gets no CORS header, so the browser keeps its page from reading the
// response. Without origins no cross origin call is allowed.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}

	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get(_headerOrigin)
			if origin == "" {
				h.ServeHTTP(w, r)
				return
			}

			// the answer depends on the origin: caches must tell them apart
			w.Header().Add(httpconst.HeaderVary, _headerOrigin)

			if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")

				if isPreflight(r) {
					preflight(w, r)
					return
				}
			}

			h.ServeHTTP(w, r)
		})
	}
}

func isPreflight(r *http.Request) bool {
	return r.Method == http.MethodOptions &&
		r.Header.Get("Access-Control-Request-Method") != ""
}

// preflight answers the preflight of an allowed origin: it may use the
// methods of _allowMethods with the headers of _allowHeaders.
func preflight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Headers", _allowHeaders)
	w.Header().Set("Access-Control-Allow-Methods", _allowMethods)
	// Headers set after WriteHeader are dropped, so cache the preflight first.
	w.Header().Set("Access-Control-Max-Age", _maxAge)
	w.WriteHeader(http.StatusNoContent)

	szlog.Debugf("preflight request for %q", r.URL.Path)
}
