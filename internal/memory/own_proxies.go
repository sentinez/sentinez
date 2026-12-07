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

package memory

import (
	"sync"

	"github.com/sentinez/core/szhttp"
)

// ownProxies the proxies a namespace has of its own, dialing with its
// upstream TLS settings, by namespace: the ones a swap or an unload
// replaces are closed, rather than left to the idle timeout of their
// connections.
type ownProxies struct {
	mu   sync.Mutex
	byNs map[string][]szhttp.ReverseProxy
}

func newOwnProxies() *ownProxies {
	return &ownProxies{byNs: make(map[string][]szhttp.ReverseProxy)}
}

// swap makes proxies the own ones of namespace ns and closes the idle
// connections of the ones it had; nil proxies unload ns. A request in
// flight on a previous one is not cut.
func (o *ownProxies) swap(ns string, proxies []szhttp.ReverseProxy) {
	o.mu.Lock()
	prev := o.byNs[ns]
	if len(proxies) == 0 {
		delete(o.byNs, ns)
	} else {
		o.byNs[ns] = proxies
	}
	o.mu.Unlock()

	for _, p := range prev {
		p.CloseIdleConnections()
	}
}
