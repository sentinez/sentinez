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

package cdncache

import (
	"encoding/binary"
	"errors"
)

// _version is the first byte of an encoded entry: a store shared by edges
// of other versions skips what it cannot read.
const _version = 1

var errCorrupt = errors.New("cdn cache: corrupt entry")

// headerSize the bytes of the names and values of h, and the count of
// its values.
func headerSize(h map[string][][]byte) (size, values int) {
	for k, vs := range h {
		size += len(k)
		for _, v := range vs {
			size += len(v)
		}

		values += len(vs)
	}

	return size, values
}

// encodedSize bounds the bytes of encode(e): each count and length is a
// varint of at most binary.MaxVarintLen64 bytes.
func encodedSize(e *Entry) int {
	const v = binary.MaxVarintLen64

	size, values := headerSize(e.Headers)

	return 1 + 2*v + size + len(e.Body) + 2*v*len(e.Headers) + v*values
}

// encode e as a remote store keeps it, into a buffer of n bytes,
// encodedSize(e): _version, the status, the headers (count, then each
// name and its values, length-prefixed) and the body.
func encode(e *Entry, n int) []byte {
	b := make([]byte, 0, n)
	b = append(b, _version)
	b = binary.AppendUvarint(b, uint64(e.StatusCode))
	b = binary.AppendUvarint(b, uint64(len(e.Headers)))

	for k, vs := range e.Headers {
		b = appendBytes(b, []byte(k))
		b = binary.AppendUvarint(b, uint64(len(vs)))

		for _, v := range vs {
			b = appendBytes(b, v)
		}
	}

	return append(b, e.Body...)
}

// decode an entry of encode; its slices share b.
func decode(b []byte) (*Entry, error) {
	if len(b) == 0 || b[0] != _version {
		return nil, errCorrupt
	}

	r := reader{b: b[1:]}
	e := &Entry{StatusCode: int(r.uvarint())}

	count := r.count()
	e.Headers = make(map[string][][]byte, count)
	for range count {
		k := string(r.bytes())
		e.Headers[k] = r.values()
	}

	if r.err {
		return nil, errCorrupt
	}

	e.Body = r.b

	return e, nil
}

// appendBytes appends v to b, length-prefixed.
func appendBytes(b, v []byte) []byte {
	return append(binary.AppendUvarint(b, uint64(len(v))), v...)
}

// reader reads an encoded entry; err is set at the first bad read, which
// then reads zeros.
type reader struct {
	b   []byte
	err bool
}

// count a count of items, each taking a byte at least: one past the
// bytes left fails before anything is allocated for it.
func (r *reader) count() uint64 {
	n := r.uvarint()
	if n > uint64(len(r.b)) {
		r.err, r.b = true, nil
		return 0
	}

	return n
}

func (r *reader) uvarint() uint64 {
	v, n := binary.Uvarint(r.b)
	if n <= 0 {
		r.err, r.b = true, nil
		return 0
	}

	r.b = r.b[n:]

	return v
}

// bytes a length-prefixed slice.
func (r *reader) bytes() []byte {
	n := r.uvarint()
	if n > uint64(len(r.b)) {
		r.err, r.b = true, nil
		return nil
	}

	v := r.b[:n:n]
	r.b = r.b[n:]

	return v
}

// values the values of a header: a count, then each length-prefixed.
func (r *reader) values() [][]byte {
	vs := make([][]byte, r.count())
	for i := range vs {
		vs[i] = r.bytes()
	}

	return vs
}
