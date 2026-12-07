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

// proxyPool the proxies the namespaces hold, so the ones none holds any
// more are closed rather than left to the idle timeout of their
// connections. The proxies without upstream TLS settings are shared by
// target among every namespace dialing it, each counting its references:
// one per namespace holding it (swap) and one per build not yet swapped
// in or released (acquire). The others are the own ones of a namespace.
type proxyPool struct {
	mu     sync.Mutex
	shared map[string]*sharedProxy
	// held the proxies of each namespace, as its last swap set them
	held map[string]heldProxies
}

type sharedProxy struct {
	proxy szhttp.ReverseProxy
	refs  int
}

// heldProxies the proxies of a namespace: the targets of the shared
// ones, each with a reference, and its own ones.
type heldProxies struct {
	shared []string
	own    []szhttp.ReverseProxy
}

func newProxyPool() *proxyPool {
	return &proxyPool{
		shared: make(map[string]*sharedProxy),
		held:   make(map[string]heldProxies),
	}
}

// acquire returns the shared proxy of target, made by maker when there
// is none, and takes a reference on it, given back by swap or release.
func (p *proxyPool) acquire(maker ProxyMaker, target string,
) (szhttp.ReverseProxy, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if sp, ok := p.shared[target]; ok {
		sp.refs++
		return sp.proxy, nil
	}

	proxy, err := maker.AcceptReverse(target, nil)
	if err != nil {
		return nil, err
	}

	p.shared[target] = &sharedProxy{proxy: proxy, refs: 1}

	return proxy, nil
}

// swap makes h the proxies of namespace ns and releases the ones it held;
// an empty h unloads ns. A request in flight on a released one is not
// cut.
func (p *proxyPool) swap(ns string, h heldProxies) {
	p.mu.Lock()
	prev := p.held[ns]
	if len(h.shared) == 0 && len(h.own) == 0 {
		delete(p.held, ns)
	} else {
		p.held[ns] = h
	}
	p.mu.Unlock()

	p.release(prev)
}

// release gives back the references of h, then closes the idle
// connections of its own proxies and of the shared ones left without a
// reference, which are deleted.
func (p *proxyPool) release(h heldProxies) {
	var unused []szhttp.ReverseProxy

	p.mu.Lock()
	for _, target := range h.shared {
		sp, ok := p.shared[target]
		if !ok {
			continue
		}

		if sp.refs--; sp.refs > 0 {
			continue
		}

		delete(p.shared, target)
		unused = append(unused, sp.proxy)
	}
	p.mu.Unlock()

	for _, proxy := range h.own {
		proxy.CloseIdleConnections()
	}

	for _, proxy := range unused {
		proxy.CloseIdleConnections()
	}
}
