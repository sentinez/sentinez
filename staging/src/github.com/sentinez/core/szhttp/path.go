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

package szhttp

import "bytes"

const _slash = '/'

var (
	_slashByte  = []byte{_slash}
	_slashSlash = []byte("//")
)

// CanonicalPath returns the form of path, the percent-encoded path of a
// request, an edge routes and sends upstream: its dot segments resolved,
// an escaped dot (%2e) being one (RFC 3986, 6.2.2), and its repeated
// slashes collapsed. The other escapes stay, so an object name keeps its
// %2F. path itself is returned when it is canonical.
//
// It reports false when the servers do not agree on what path names: with
// an invalid escape, or a dot segment only some of them resolve: next to an
// escaped slash (/x/..%2Fadmin), for those which decode it first, next to a
// backslash (/x/..\admin), for those which read it as a slash, or before a
// semicolon (/x/..;/admin), for those which drop the path parameters. The
// escaped ones (%5C, %3B) count as well.
func CanonicalPath(path []byte) ([]byte, bool) {
	if len(path) == 0 || string(path) == "*" {
		return path, true
	}

	// a relative path is sent upstream under /
	canonical := path[0] == _slash
	for rest, more := bytes.TrimPrefix(path, _slashByte), true; more; {
		var segment []byte
		segment, rest, more = bytes.Cut(rest, _slashByte)

		dots, ok := dotSegment(segment)
		if !ok {
			return nil, false
		}

		if dots > 0 || len(segment) == 0 && more {
			canonical = false
		}
	}

	if canonical {
		return path, true
	}

	return resolve(path), true
}

// DecodePath returns path, percent-encoded, decoded once, its slashes
// collapsed (CollapseSlashes): the Path of an engine that keeps the encoded
// one. An invalid escape stays as is. path itself is returned when it has
// nothing to decode.
func DecodePath(path []byte) []byte {
	if bytes.IndexByte(path, '%') < 0 {
		return CollapseSlashes(path)
	}

	out := make([]byte, 0, len(path))
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c == '%' {
			if decoded, ok := unescape(path[i:]); ok {
				c = decoded
				i += 2
			}
		}

		out = append(out, c)
	}

	return CollapseSlashes(out)
}

// CollapseSlashes returns path, decoded, with its repeated slashes, which
// CanonicalPath leaves when they are escaped, as one: what the rules and
// the routes match. path itself is returned when it has none.
func CollapseSlashes(path []byte) []byte {
	if !bytes.Contains(path, _slashSlash) {
		return path
	}

	out := make([]byte, 0, len(path))
	for i, c := range path {
		if c != _slash || i == 0 || path[i-1] != _slash {
			out = append(out, c)
		}
	}

	return out
}

// resolve returns path, whose segments dotSegment accepts, without its dot
// segments nor empty ones, but the last: a directory stays one.
func resolve(path []byte) []byte {
	out := make([]byte, 0, len(path)+1)
	dir := false

	for segment := range bytes.SplitSeq(path, _slashByte) {
		dots, _ := dotSegment(segment)
		dir = dots > 0 || len(segment) == 0

		switch {
		case dots == 2:
			out = out[:max(bytes.LastIndexByte(out, _slash), 0)]
		case !dir:
			out = append(out, _slash)
			out = append(out, segment...)
		}
	}

	if dir || len(out) == 0 {
		out = append(out, _slash)
	}

	return out
}

// dotSegment returns the dots of segment when it is a dot segment, 1 or 2,
// else 0. It reports false when segment has an invalid escape, or is one
// only for some servers (see CanonicalPath).
func dotSegment(segment []byte) (int, bool) {
	// the part since the last escaped slash or backslash
	size, dots, split := 0, 0, false

	for i := 0; i < len(segment); i++ {
		c := segment[i]
		if c == '%' {
			var ok bool
			if c, ok = unescape(segment[i:]); !ok {
				return 0, false
			}

			i += 2
		}

		// a slash of segment is an escaped one
		switch c {
		case _slash, '\\', ';':
			if isDots(size, dots) {
				return 0, false
			}
		case '.':
			dots++
		}

		size++
		if c == _slash || c == '\\' {
			size, dots, split = 0, 0, true
		}
	}

	if !isDots(size, dots) {
		return 0, true
	}

	return dots, !split
}

// isDots reports whether a segment of size bytes, dots of them dots, is "."
// or "..".
func isDots(size, dots int) bool {
	return size == dots && (size == 1 || size == 2)
}

// unescape the byte the escape b starts with stands for, false when it is
// invalid.
func unescape(b []byte) (byte, bool) {
	if len(b) < 3 {
		return 0, false
	}

	hi, okHi := unhex(b[1])
	lo, okLo := unhex(b[2])

	return hi<<4 | lo, okHi && okLo
}

func unhex(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}
