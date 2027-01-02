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

package upstream

import (
	"net"
	"slices"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// _passthroughPort the port of the upstreams a passthrough connection goes
// to: the one of HTTPS, as the upstream servers carry none.
const _passthroughPort = "443"

// PassthroughAddrs the upstreams of res on port 443, each once, in the
// order of its locations.
func PassthroughAddrs(res *edgepb.Resource) []string {
	upstreams := Of(res)
	addrs := make([]string, 0, len(upstreams))
	for _, u := range upstreams {
		addr := net.JoinHostPort(u.GetServer(), _passthroughPort)
		// a server used over both protocols
		if !slices.Contains(addrs, addr) {
			addrs = append(addrs, addr)
		}
	}

	return addrs
}
