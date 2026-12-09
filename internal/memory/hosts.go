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
	"strings"
	"sync"

	"github.com/sentinez/pkg/sznormalize"
	"github.com/sentinez/pkg/szsync"
)

// hosts resolves the host of a request to its namespace: the internal
// domain <namespace>.<SZ_EDGE_DOMAIN>, else the custom domain of a loaded
// setting.
type hosts struct {
	// suffix "." + SZ_EDGE_DOMAIN, normalized; "" without one
	suffix string

	// mu orders the claims; byDomain is read without it
	mu       sync.Mutex
	byDomain *szsync.Map[string, string]
}

// newHosts the hosts of the internal domain base (SZ_EDGE_DOMAIN); ""
// serves the custom domains only.
func newHosts(base string) *hosts {
	h := &hosts{byDomain: szsync.NewMap[string, string]()}
	if base = sznormalize.ResourceDomain(base); base != "" {
		h.suffix = "." + base
	}

	return h
}

// namespace of host, a domain the edge serves. A custom domain is never
// under SZ_EDGE_DOMAIN but the one of a setting stored before namespace,
// which keeps its name: the custom domains are looked up first.
func (h *hosts) namespace(host string) (string, bool) {
	host = sznormalize.ResourceDomain(host)
	if ns, ok := h.byDomain.Load(host); ok {
		return ns, true
	}

	return h.label(host)
}

// label the namespace of the internal domain host: its first label, when
// the rest is SZ_EDGE_DOMAIN.
func (h *hosts) label(host string) (string, bool) {
	if h.suffix == "" {
		return "", false
	}

	label, ok := strings.CutSuffix(host, h.suffix)
	if !ok || label == "" || strings.Contains(label, ".") {
		return "", false
	}

	return label, true
}

// internal reports whether domain is under SZ_EDGE_DOMAIN: the namespaces
// own those names, no custom domain may take one.
func (h *hosts) internal(domain string) bool {
	return h.suffix != "" && (strings.HasSuffix(domain, h.suffix) ||
		domain == h.suffix[1:])
}

// claim gives the custom domain to namespace ns, unless another one holds
// it: it returns the holder. An empty domain is no claim.
func (h *hosts) claim(domain, ns string) (string, bool) {
	if domain == "" {
		return ns, true
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if holder, ok := h.byDomain.Load(domain); ok && holder != ns {
		return holder, false
	}

	h.byDomain.Store(domain, ns)

	return ns, true
}

// release frees the custom domain if namespace ns holds it.
func (h *hosts) release(domain, ns string) {
	if domain == "" {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if holder, ok := h.byDomain.Load(domain); ok && holder == ns {
		h.byDomain.Delete(domain)
	}
}
