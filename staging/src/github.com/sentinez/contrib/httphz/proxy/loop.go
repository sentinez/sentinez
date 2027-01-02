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

package proxyhz

import (
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
)

// markLoop adds the edge to the CDN-Loop header of the request, false when
// it went through the edge too many times already.
func markLoop(ctx szhttp.Context) bool {
	value, ok := szhttp.NextLoop(
		headerLines(ctx, httpconst.HeaderCDNLoop))
	if !ok {
		return false
	}

	ctx.SetHeader([]byte(httpconst.HeaderCDNLoop), []byte(value))

	return true
}

// keepLoop takes CDN-Loop out of the Connection header of a websocket, which
// is sent without the headers it names.
func keepLoop(ctx szhttp.Context) {
	connection, ok := szhttp.ConnectionWithout(
		headerLines(ctx, httpconst.HeaderConnection), nil)
	if ok {
		ctx.SetHeader([]byte(httpconst.HeaderConnection),
			[]byte(connection))
	}
}

// headerLines a copy of the lines of the request header name.
func headerLines(ctx szhttp.Context, name string) []string {
	var lines []string
	for _, line := range ctx.HeaderValues([]byte(name)) {
		lines = append(lines, string(line))
	}

	return lines
}
