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

	"github.com/sentinez/common/szdef/normalize"
)

// hosts resolves the host of a request to its namespace: the internal
// domain <namespace>.<SZ_EDGE_DOMAIN> of a held namespace, else the custom
// domain of a loaded setting.
type hosts struct {
	// suffix "." + SZ_EDGE_DOMAIN, normalized; "" without one
	suffix string

	// owners the holder of each namespace
	owners *claims
	// byDomain the namespace of each custom domain
	byDomain *claims
}

// newHosts the hosts of the internal domain base (SZ_EDGE_DOMAIN) and the
// namespaces of owners; "" serves the custom domains only.
func newHosts(base string, owners *claims) *hosts {
	h := &hosts{owners: owners, byDomain: newClaims()}
	if base = normalize.ResourceDomain(base); base != "" {
		h.suffix = "." + base
	}

	return h
}

// namespace of host, a domain the edge serves. A custom domain is never
// under SZ_EDGE_DOMAIN but the one of a setting stored before namespace,
// which keeps its name only while no resource holds the namespace it
// names: an internal domain is the one of its namespace.
func (h *hosts) namespace(host string) (string, bool) {
	host = normalize.ResourceDomain(host)
	label, internal := h.label(host)
	if internal {
		if _, held := h.owners.holder(label); held {
			return label, true
		}
	}

	if ns, ok := h.byDomain.holder(host); ok {
		return ns, true
	}

	return label, internal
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

	return h.byDomain.claim(domain, ns)
}

// release frees the custom domain if namespace ns holds it, and reports
// whether it did.
func (h *hosts) release(domain, ns string) bool {
	return domain != "" && h.byDomain.release(domain, ns)
}
