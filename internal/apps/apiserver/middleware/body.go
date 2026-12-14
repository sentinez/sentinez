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

package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"
)

// MaxBodyBytes is the largest request body the api server reads.
const MaxBodyBytes = 1 << 20

var errTooLarge = errors.New("request body too large")

// BodyLimit reads the request body, at most limit bytes, before any
// handler: a longer one is answered 413, whatever the path and whoever
// would read it next, and the handlers read the buffered copy.
func BodyLimit(limit int64) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil || r.Body == http.NoBody {
				h.ServeHTTP(w, r)
				return
			}

			body, err := readBody(w, r, limit)
			if err != nil {
				writeBodyError(w, err)
				return
			}

			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			h.ServeHTTP(w, r)
		})
	}
}

// readBody the body of r, errTooLarge past limit, announced or sent.
func readBody(w http.ResponseWriter, r *http.Request,
	limit int64) ([]byte, error) {
	if r.ContentLength > limit {
		return nil, errTooLarge
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		return body, nil
	}

	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return nil, errTooLarge
	}

	return nil, err
}

func writeBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errTooLarge) {
		http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge),
			http.StatusRequestEntityTooLarge)

		return
	}

	http.Error(w, "read request body", http.StatusBadRequest)
}
