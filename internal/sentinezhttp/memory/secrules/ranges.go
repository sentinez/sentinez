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

package secrules

import (
	"net/netip"

	"github.com/sentinez/core/modules/szrule"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// BlockedPrefixes the IP ranges the rules of chain, built by Build, block
// whatever the request: the rules of action block whose expr matches by
// client IP alone (szrule.IPPrefixes). As a block ends the request
// whatever its priority, their clients can be refused before any
// request, in the TLS handshake.
func BlockedPrefixes(chain []Entry) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, e := range chain {
		action := e.Rule.GetAction().GetType()
		if action != secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK {
			continue
		}

		if p, ok := szrule.IPPrefixes(e.Rule.GetExpr()); ok {
			prefixes = append(prefixes, p...)
		}
	}

	return prefixes
}
