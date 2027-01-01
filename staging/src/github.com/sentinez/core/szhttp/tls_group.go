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

import (
	"crypto/tls"
	"strings"
)

// _groupMLKEM what the IANA name of every post-quantum group holds.
const _groupMLKEM = "MLKEM"

// TLSGroupName the name of a TLS key exchange group (Request.TLSGroup) in
// the IANA registry of the TLS supported groups, "" for 0. crypto/tls
// already gives the IANA name of the other groups, the post-quantum ones.
func TLSGroupName(group tls.CurveID) string {
	switch group {
	case 0:
		return ""
	case tls.X25519:
		return "x25519"
	case tls.CurveP256:
		return "secp256r1"
	case tls.CurveP384:
		return "secp384r1"
	case tls.CurveP521:
		return "secp521r1"
	default:
		return group.String()
	}
}

// IsPostQuantum reports whether the key exchange group, hybrid or not,
// resists a quantum computer; false for 0, no TLS.
func IsPostQuantum(group tls.CurveID) bool {
	return strings.Contains(TLSGroupName(group), _groupMLKEM)
}

// TLSHybrids the post-quantum groups crypto/tls negotiates by default. It
// prefers them to any classical one, so a client supporting one gets it,
// unless GODEBUG turns them off. MLKEM1024 is post-quantum but off by
// default: a client supporting it and x25519 gets x25519.
func TLSHybrids() []tls.CurveID {
	return []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768,
		tls.SecP384r1MLKEM1024}
}
