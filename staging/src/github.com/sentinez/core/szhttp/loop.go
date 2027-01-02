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
	"net/http"
	"strings"

	"github.com/sentinez/common/szdef/code"
	"github.com/sentinez/core/szbytestr"
)

const (
	// LoopId the id of the edge in the CDN-Loop header (RFC 8586) of the
	// requests it sends upstream, the same one for every edge.
	LoopId = code.BaseName
	// MaxLoops how many times a request may have gone through an edge
	// before: an edge may be the upstream of another one, a few times.
	MaxLoops = 5
)

// NextLoop returns the CDN-Loop header of a request sent upstream, which
// came with lines: their proxies, then the edge. It reports false when the
// request went through MaxLoops edges already: an upstream of the edge is
// the edge itself.
func NextLoop(lines []string) (string, bool) {
	seen := 0
	for _, line := range lines {
		for proxy := range strings.SplitSeq(line, ",") {
			id, _, _ := strings.Cut(proxy, ";")
			if strings.EqualFold(strings.TrimSpace(id), LoopId) {
				seen++
			}
		}
	}

	if seen >= MaxLoops {
		return "", false
	}

	if len(lines) == 0 {
		return LoopId, true
	}

	return strings.Join(lines, ", ") + ", " + LoopId, true
}

// LoopDetected answers a request that loops (NextLoop).
func LoopDetected(ctx Context) error {
	return String(ctx, http.StatusLoopDetected, szbytestr.LoopDetected)
}
