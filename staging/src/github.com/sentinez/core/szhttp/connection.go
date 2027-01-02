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
	"slices"
	"strings"

	"github.com/sentinez/core/szhttp/httpconst"
)

// _hopTokens the headers a proxy never forwards, whatever Connection
// names.
var _hopTokens = []string{
	httpconst.HeaderConnection, "Proxy-Connection", "Keep-Alive",
	"Proxy-Authenticate", "Proxy-Authorization", "TE", "Trailer",
	"Transfer-Encoding", httpconst.HeaderUpgrade, "close",
}

// ConnectionWithout returns lines, the values of the Connection header of a
// request, as one value without the headers of set, those the edge set on
// it: a proxy removes the headers Connection names, and the client may
// only name its own. CDN-Loop, which every proxy of the edge sets, is always
// one of them. It returns "" and false when lines name none of set.
func ConnectionWithout(lines []string, set map[string]string) (string,
	bool) {
	// most requests name none: nothing is built for them
	if !slices.ContainsFunc(lines, func(line string) bool {
		return namesSet(set, line)
	}) {
		return "", false
	}

	var kept []string
	for _, line := range lines {
		for name := range strings.SplitSeq(line, ",") {
			name = strings.TrimSpace(name)
			if !isSet(set, name) {
				kept = append(kept, name)
			}
		}
	}

	return strings.Join(kept, ", "), true
}

// namesSet reports whether line, one of the Connection header, names a
// header of set.
func namesSet(set map[string]string, line string) bool {
	for name := range strings.SplitSeq(line, ",") {
		if isSet(set, strings.TrimSpace(name)) {
			return true
		}
	}

	return false
}

// isSet reports whether set has the header name, a hop-by-hop one aside.
func isSet(set map[string]string, name string) bool {
	same := func(other string) bool { return strings.EqualFold(other, name) }
	if same(httpconst.HeaderCDNLoop) {
		return true
	}

	if slices.ContainsFunc(_hopTokens, same) {
		return false
	}

	for k := range set {
		if same(k) {
			return true
		}
	}

	return false
}
