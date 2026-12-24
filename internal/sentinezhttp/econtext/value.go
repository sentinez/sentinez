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

package econtext

import (
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
)

const (
	// MaxValueBytes the most an event keeps of one value the client or
	// the origin chose (a path, a header): the events wait in memory
	// while Kafka is down, and it refuses the ones over 1 MB.
	MaxValueBytes = 8 << 10
	// CutMark ends a value that was cut to MaxValueBytes.
	CutMark = "[truncated]"
)

// KeepValue returns b, a value the getters of ctx returned, as a string
// an event may keep past the request (see szhttp.Keep), cut to
// MaxValueBytes.
func KeepValue(ctx szhttp.Context, b []byte) string {
	if len(b) <= MaxValueBytes {
		return szhttp.Keep(ctx, b)
	}

	return CutValue(bytesconv.B2s(b))
}

// CutValue returns s, or, when it is over MaxValueBytes, a copy of its
// start followed by CutMark.
func CutValue(s string) string {
	if len(s) <= MaxValueBytes {
		return s
	}

	return s[:MaxValueBytes] + CutMark
}
