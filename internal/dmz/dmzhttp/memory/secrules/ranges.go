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
	"slices"

	"github.com/sentinez/defense/szrule"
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
		if !e.blocks() {
			continue
		}

		if p, ok := szrule.IPPrefixes(e.Rule.GetExpr()); ok {
			prefixes = append(prefixes, p...)
		}
	}

	return prefixes
}

// BlocksClassical reports whether a rule of chain, built by Build, blocks
// the clients without a post-quantum key exchange whatever the request
// (szrule.MatchesClassical): they too can be refused in the TLS handshake,
// before they send a request that can be decrypted later.
func BlocksClassical(chain []Entry) bool {
	return slices.ContainsFunc(chain, func(e Entry) bool {
		return e.blocks() && szrule.MatchesClassical(e.Rule.GetExpr())
	})
}

// blocks reports whether the action of the rule is block.
func (e Entry) blocks() bool {
	return e.Rule.GetAction().GetType() ==
		secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK
}
