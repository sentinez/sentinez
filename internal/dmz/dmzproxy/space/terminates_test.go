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

package space

import (
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _edgeDomain = "sentinez.test"

// nsSetting the setting of resource id at namespace ns and custom domain.
func nsSetting(id, ns, domain string, mode edgepb.TlsMode) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: id},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Id: id, Namespace: ns, Domain: domain, TlsMode: mode,
		}},
	}
}

// hostRegistry a registry of the internal domain _edgeDomain, with settings
// loaded and unloaded when the test ends.
func hostRegistry(t *testing.T, settings ...*edgepb.Setting) *Registry {
	t.Helper()

	r := newSyncRegistryOf(_edgeDomain)
	for _, s := range settings {
		r.load(s.GetIngress().GetResource().GetId(), s)
		t.Cleanup(func() {
			r.unload(s.GetIngress().GetResource().GetId(), sources.Namespace(s))
		})
	}

	return r
}

func TestNamespaceOfHost(t *testing.T) {
	r := hostRegistry(t,
		nsSetting("rsrc_ns", "abc", "shop.example.com",
			edgepb.TlsMode_TLS_MODE_TERMINATE),
		nsSetting("rsrc_legacy", "", "legacy.example.com",
			edgepb.TlsMode_TLS_MODE_TERMINATE),
	)

	tests := []struct {
		name     string
		giveHost string
		wantNs   string
		wantOk   bool
	}{
		{"internal domain", "abc." + _edgeDomain, "abc", true},
		{"internal case and dot", "ABC.Sentinez.Test.", "abc", true},
		{"custom domain", "Shop.Example.com", "abc", true},
		{"setting without namespace", "legacy.example.com",
			"legacy.example.com", true},
		{"nested label", "x.abc." + _edgeDomain, "", false},
		{"edge domain itself", _edgeDomain, "", false},
		{"unknown", "other.example.com", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns, ok := r.Namespace(tt.giveHost)

			assert.Equal(t, tt.wantOk, ok)
			assert.Equal(t, tt.wantNs, ns)
		})
	}
}

func TestTerminates(t *testing.T) {
	r := hostRegistry(t,
		nsSetting("rsrc_term", "term", "term.example.com",
			edgepb.TlsMode_TLS_MODE_TERMINATE),
		nsSetting("rsrc_pass", "pass", "pass.example.com", _passthrough),
	)

	tests := []struct {
		name     string
		giveName string
		want     bool
	}{
		{"internal domain", "term." + _edgeDomain, true},
		{"custom domain", "Term.Example.com.", true},
		{"passthrough", "pass.example.com", false},
		{"passthrough internal", "pass." + _edgeDomain, false},
		{"namespace without setting", "none." + _edgeDomain, false},
		{"unknown domain", "other.example.com", false},
		{"no server name", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := r.Terminates(tt.giveName)

			assert.Equal(t, tt.want, ok)
		})
	}
}

func TestLoadRefusesTakenOrInternalDomain(t *testing.T) {
	r := hostRegistry(t, nsSetting("rsrc_a", "aaa", "a.example.com",
		edgepb.TlsMode_TLS_MODE_TERMINATE))

	tests := []struct {
		name    string
		giveSet *edgepb.Setting
	}{
		{"domain of another namespace", nsSetting("rsrc_b", "bbb",
			"a.example.com", edgepb.TlsMode_TLS_MODE_TERMINATE)},
		{"domain under the internal one", nsSetting("rsrc_c", "ccc",
			"aaa."+_edgeDomain, edgepb.TlsMode_TLS_MODE_TERMINATE)},
		{"neither namespace nor domain", nsSetting("rsrc_d", "", "",
			edgepb.TlsMode_TLS_MODE_TERMINATE)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r.load(tt.giveSet.GetIngress().GetResource().GetId(), tt.giveSet)

			assert.False(t, loadedNs(r,
				tt.giveSet.GetIngress().GetResource().GetNamespace()))
			ns, ok := r.Namespace("a.example.com")
			require.True(t, ok)
			assert.Equal(t, "aaa", ns)
		})
	}
}

func TestLoadMovesCustomDomain(t *testing.T) {
	r := hostRegistry(t, nsSetting("rsrc_mv", "mv", "old.example.com",
		edgepb.TlsMode_TLS_MODE_TERMINATE))

	r.load("rsrc_mv", nsSetting("rsrc_mv", "mv", "new.example.com",
		edgepb.TlsMode_TLS_MODE_TERMINATE))

	_, ok := r.Namespace("old.example.com")
	assert.False(t, ok, "the old domain is released")
	ns, ok := r.Namespace("new.example.com")
	require.True(t, ok)
	assert.Equal(t, "mv", ns)
}

func TestUnloadReleasesCustomDomain(t *testing.T) {
	r := hostRegistry(t)
	r.load("rsrc_un", nsSetting("rsrc_un", "un", "un.example.com",
		edgepb.TlsMode_TLS_MODE_TERMINATE))

	require.True(t, r.unload("rsrc_un", "un"))

	_, ok := r.Namespace("un.example.com")
	assert.False(t, ok)
}

// TestInternalDomainIsOfItsNamespace checks that a setting stored without
// a namespace, whose domain is the internal domain of another one, never
// receives its traffic, whichever loads first.
func TestInternalDomainIsOfItsNamespace(t *testing.T) {
	const domain = "victim." + _edgeDomain
	victim := nsSetting("rsrc_victim", "victim", "",
		edgepb.TlsMode_TLS_MODE_TERMINATE)
	other := nsSetting("rsrc_other", "", domain,
		edgepb.TlsMode_TLS_MODE_TERMINATE)

	tests := []struct {
		name    string
		giveSet []*edgepb.Setting
		wantNs  string
	}{
		{"namespace first", []*edgepb.Setting{victim, other}, "victim"},
		{"domain first", []*edgepb.Setting{other, victim}, "victim"},
		{"namespace held by none", []*edgepb.Setting{other}, domain},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := hostRegistry(t, tt.giveSet...).Terminates(domain)

			require.True(t, ok)
			assert.Equal(t, tt.wantNs, s.Resource().GetNamespace())
		})
	}
}
