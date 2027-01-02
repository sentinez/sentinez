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

package httpx

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
)

// _maxBodyPrealloc bounds what Body allocates on the word of the
// Content-Length, before the bytes come: a client declaring a large body
// and sending it slowly holds no more.
const _maxBodyPrealloc = 64 << 10

// request the request of a Context.
type request struct {
	*http.Request
	// reqBody the first bytes of the request body, read by the first
	// Body of the request (reqBodyRead).
	reqBody     []byte
	reqBodyRead bool
}

// body the first limit bytes of the request body, read once per request.
// The request body then gives them again before the rest, so the upstream
// gets it whole.
func (in *request) body(limit int64) []byte {
	if !in.reqBodyRead {
		in.reqBodyRead = true
		in.reqBody = in.readBody(limit)
	}

	return in.reqBody
}

// hasBody reports whether the request has a body. The HTTP/3 server gives
// the length of no body as unknown, as the one of a body without a
// Content-Length: a byte is read to tell, and put back.
func (in *request) hasBody() bool {
	switch {
	case in.reqBodyRead && len(in.reqBody) > 0:
		return true
	case in.ContentLength >= 0:
		return in.ContentLength > 0
	case in.ProtoMajor < 3:
		return true
	}

	return !in.reqBodyRead && in.peek()
}

// peek reports whether the request body has a first byte, which it gives
// again. An empty one stays as it is: most requests have none.
func (in *request) peek() bool {
	if in.Body == nil || in.Body == http.NoBody {
		return false
	}

	first := make([]byte, 1)
	if n, _ := io.ReadFull(in.Body, first); n == 0 {
		return false
	}

	replay := &replayBody{rest: in.Body}
	replay.head.Reset(first)
	in.Body = replay

	return true
}

// readBody reads the first limit bytes of the request body, and puts them
// back in front of the rest.
func (in *request) readBody(limit int64) []byte {
	if in.Body == nil || in.Body == http.NoBody {
		return nil
	}

	var buf bytes.Buffer
	if n := in.ContentLength; n > 0 {
		// MinRead more: ReadFrom grows the buffer to read the EOF
		buf.Grow(int(min(n, limit, _maxBodyPrealloc)) + bytes.MinRead)
	}

	// one allocation for the readers: the limited one and the replay
	replay := &replayBody{rest: in.Body}
	replay.limit = io.LimitedReader{R: in.Body, N: limit}

	// A body cut short (the client left, a read timeout) gives the
	// bytes that came: the rules still see them, the upstream gets the
	// same error after them.
	_, _ = buf.ReadFrom(&replay.limit)
	replay.head.Reset(buf.Bytes())
	in.Body = replay

	if buf.Len() == 0 {
		return nil
	}

	return buf.Bytes()
}

// replayBody a request body whose first bytes were read by Body: they
// come again, then the rest.
type replayBody struct {
	// head the bytes read by Body.
	head bytes.Reader
	// rest the request body.
	rest io.ReadCloser
	// limit what Body reads rest through.
	limit io.LimitedReader
}

// Read implements io.Reader.
func (r *replayBody) Read(p []byte) (int, error) {
	if r.head.Len() > 0 {
		return r.head.Read(p)
	}

	return r.rest.Read(p)
}

// Close implements io.Closer.
func (r *replayBody) Close() error {
	return r.rest.Close()
}

// byteValues the values of m as bytes, the strings themselves, not a
// copy. Every value shares one array, each list capped at its length:
// appending to one copies it, not overwriting the next.
func byteValues[M ~map[string][]string](m M) map[string][][]byte {
	n := 0
	for _, vs := range m {
		n += len(vs)
	}

	all := make([][]byte, n)
	out := make(map[string][][]byte, len(m))
	for k, vs := range m {
		values := all[:len(vs):len(vs)]
		all = all[len(vs):]
		for i, v := range vs {
			values[i] = bytesconv.S2b(v)
		}

		out[k] = values
	}

	return out
}

// The query is read as an upstream may: every pair, a semicolon being text
// and an escape that is none kept as is. url.ParseQuery skips such a pair,
// which the upstream still gets: a rule would not see it.

// queryValue the first value of key in the query raw, reporting whether
// there is one. Parsing stops at key.
func queryValue(raw, key string) (string, bool) {
	for raw != "" {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")

		k, v, _ := strings.Cut(pair, "=")
		if pair != "" && unescapeQuery(k) == key {
			return unescapeQuery(v), true
		}
	}

	return "", false
}

// appendQueryValues appends every value of key in the query raw to dst, in
// order.
func appendQueryValues(dst [][]byte, raw, key string) [][]byte {
	for raw != "" {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")

		k, v, _ := strings.Cut(pair, "=")
		if pair != "" && unescapeQuery(k) == key {
			dst = append(dst, bytesconv.S2b(unescapeQuery(v)))
		}
	}

	return dst
}

// queryValues the values of each parameter of the query raw.
func queryValues(raw string) url.Values {
	values := make(url.Values)
	for raw != "" {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")
		if pair == "" {
			continue
		}

		k, v, _ := strings.Cut(pair, "=")
		k = unescapeQuery(k)
		values[k] = append(values[k], unescapeQuery(v))
	}

	return values
}

// unescapeQuery url.QueryUnescape of s, keeping a % that starts no escape.
func unescapeQuery(s string) string {
	if v, err := url.QueryUnescape(s); err == nil {
		return v
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		// an escape alone is decoded, or none
		if s[i] == '%' && i+2 < len(s) {
			if v, err := url.QueryUnescape(s[i : i+3]); err == nil {
				b.WriteString(v)
				i += 2

				continue
			}
		}

		if s[i] == '+' {
			b.WriteByte(' ')
		} else {
			b.WriteByte(s[i])
		}
	}

	return b.String()
}
