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

package variable

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
)

// HasVariable reports whether val holds a variable, evaluated on each
// request, or is the same on them all.
func HasVariable(val string) bool {
	return strings.Contains(val, "$")
}

// ParseProxyVal evaluates standard Nginx-like string variables.
func ParseProxyVal(ctx szhttp.Context, val string) (string, error) {
	if !HasVariable(val) {
		return val, nil
	}

	// Fast path for exact matches
	switch val {
	case VarHost:
		return bytesconv.B2s(ctx.Host()), nil
	case VarRemoteAddr:
		return bytesconv.B2s(ctx.RequestIP()), nil
	case VarScheme:
		return ctx.Scheme(), nil
	case VarRequestURI:
		return bytesconv.B2s(ctx.URI()), nil
	case VarProxyAddXForwardedFor:
		return proxyAddXForwardedFor(ctx), nil
	}

	return "", fmt.Errorf("unsupported variable: %s", val)
}

// proxyAddXForwardedFor the X-Forwarded-For of the request with the peer
// of the connection added, as nginx does. The X-Forwarded-For of the
// request is kept only when the peer is a trusted proxy, the one case
// where RequestIP is not the peer: the chain a client sends itself is
// dropped, the upstream gets the peer alone. A trusted proxy that names
// the client by X-Real-IP only gives "client, peer".
func proxyAddXForwardedFor(ctx szhttp.Context) string {
	peer := szhttp.StripPort(ctx.RemoteAddr())
	client := ctx.RequestIP()
	if bytes.Equal(client, peer) {
		return bytesconv.B2s(peer)
	}

	var buf bytes.Buffer
	ctx.VisitRequestHeaders(func(k, v []byte) {
		if !bytes.EqualFold(k, szbytestr.HeaderXForwardedFor) {
			return
		}

		if buf.Len() > 0 {
			buf.WriteString(", ")
		}
		buf.Write(v)
	})

	if buf.Len() == 0 {
		buf.Write(client)
	}

	buf.WriteString(", ")
	buf.Write(peer)

	return buf.String()
}

// IsValidHeaderKey checks if a string is a
// valid HTTP header key according to RFC 7230.
func IsValidHeaderKey(key string) bool {
	if len(key) == 0 {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !validHeaderFieldByte(c) {
			return false
		}
	}
	return true
}

func validHeaderFieldByte(c byte) bool {
	// tchar = "!" / "#" / "$" / "%" / "&" / "'" / "*" / "+" / "-" / "." /
	// "^" / "_" / "`" / "|" / "~" / DIGIT / ALPHA
	// (ASCII 33-126 excluding separators)
	if c <= 32 || c >= 127 {
		return false
	}
	switch c {
	case '(', ')', '<', '>', '@', ',', ';', ':',
		'\\', '"', '/', '[', ']', '?', '=', '{', '}':
		return false
	}
	return true
}
