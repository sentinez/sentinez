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

// sharedProxies the proxies without upstream TLS settings, by target,
// shared by every namespace dialing that target. Each counts its
// references: one per namespace using it (use) and one per build not yet
// swapped in or dropped (acquire). A proxy left without one is closed and
// deleted, so the targets nothing routes to do not pile up.
type sharedProxies struct {
	mu      sync.Mutex
	proxies map[string]*sharedProxy
	// used the targets of each namespace, as its last use set them
	used map[string][]string
}

type sharedProxy struct {
	proxy szhttp.ReverseProxy
	refs  int
}

func newSharedProxies() *sharedProxies {
	return &sharedProxies{
		proxies: make(map[string]*sharedProxy),
		used:    make(map[string][]string),
	}
}

// acquire returns the proxy of target, made by create when there is none,
// and takes a reference on it, given back by use or release.
func (s *sharedProxies) acquire(target string,
	create func() (szhttp.ReverseProxy, error),
) (szhttp.ReverseProxy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if p, ok := s.proxies[target]; ok {
		p.refs++
		return p.proxy, nil
	}

	proxy, err := create()
	if err != nil {
		return nil, err
	}

	s.proxies[target] = &sharedProxy{proxy: proxy, refs: 1}

	return proxy, nil
}

// use makes targets, each acquired, the ones of namespace ns, in place of
// the ones it used: their references go to ns, the previous ones are
// released. nil targets unload ns.
func (s *sharedProxies) use(ns string, targets []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev := s.used[ns]
	if len(targets) == 0 {
		delete(s.used, ns)
	} else {
		s.used[ns] = targets
	}

	s.releaseLocked(prev)
}

// release gives back a reference on each of targets.
func (s *sharedProxies) release(targets []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.releaseLocked(targets)
}

// releaseLocked gives back a reference on each of targets, closing and
// deleting the proxies left without one; s.mu is held.
func (s *sharedProxies) releaseLocked(targets []string) {
	for _, target := range targets {
		p, ok := s.proxies[target]
		if !ok {
			continue
		}

		if p.refs--; p.refs > 0 {
			continue
		}

		delete(s.proxies, target)
		p.proxy.CloseIdleConnections()
	}
}
