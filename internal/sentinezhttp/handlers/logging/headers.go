// Copyright 2026 Sentinéz Labs.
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

package logging

import (
	"bytes"
	"strconv"

	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
)

const (
	// _maxHeadersBytes the most an event keeps of the headers of a
	// request, besides the line that tells some were left out.
	_maxHeadersBytes = 32 << 10
	// _headerLineExtra the bytes of a header line besides its name and
	// value: ": " and the newline.
	_headerLineExtra = 3
)

// _credentialHeaders are left out of the exported events.
var _credentialHeaders = [...][]byte{
	szbytestr.HeaderAuthorization,
	szbytestr.HeaderProxyAuth,
	szbytestr.HeaderCookie,
}

// headerLines builds the headers of an event, as "Name: value" lines
// without the credential ones, the format the console parses. It keeps
// econtext.MaxValueBytes of a value, and _maxHeadersBytes in all.
type headerLines struct {
	buf []byte
	// left the bytes left out.
	left int
}

// add appends the header k: v, unless it is a credential or does not fit.
func (l *headerLines) add(k, v []byte) {
	if isCredential(k) {
		return
	}

	kept := v[:min(len(v), econtext.MaxValueBytes)]
	size := len(k) + len(kept) + _headerLineExtra
	if len(l.buf)+size > _maxHeadersBytes {
		l.left += len(k) + len(v) + _headerLineExtra
		return
	}

	l.left += len(v) - len(kept)
	l.buf = append(l.buf, k...)
	l.buf = append(l.buf, ": "...)
	l.buf = append(l.buf, kept...)
	l.buf = append(l.buf, '\n')
}

// bytes returns the lines, the last one telling how many bytes were left
// out, if any: "[truncated]: 1234 bytes". No client can send it, a header
// name holds no bracket.
func (l *headerLines) bytes() []byte {
	if l.left == 0 {
		return l.buf
	}

	b := append(l.buf, econtext.CutMark...)
	b = append(b, ": "...)
	b = strconv.AppendInt(b, int64(l.left), 10)

	return append(b, " bytes\n"...)
}

func isCredential(k []byte) bool {
	for _, h := range _credentialHeaders {
		if bytes.EqualFold(k, h) {
			return true
		}
	}

	return false
}
