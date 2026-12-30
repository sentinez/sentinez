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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// issued a certificate and its key, PEM encoded.
type issued struct {
	cert    *x509.Certificate
	key     *ecdsa.PrivateKey
	certPem string
	keyPem  string
}

func issue(t *testing.T, tmpl *x509.Certificate, parent *issued) *issued {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	signer, signerCert := key, tmpl
	if parent != nil {
		signer, signerCert = parent.key, parent.cert
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, signerCert,
		&key.PublicKey, signer)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	keyDer, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	return &issued{
		cert: cert, key: key,
		certPem: string(pem.EncodeToMemory(
			&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		keyPem: string(pem.EncodeToMemory(
			&pem.Block{Type: "PRIVATE KEY", Bytes: keyDer})),
	}
}

func caTmpl(serial int64, name string) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
}

func leafTmpl(serial int64, domain string, notAfter time.Time,
) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    time.Now().Add(-2 * time.Hour),
		NotAfter:     notAfter,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
}

func newTestSealer(t *testing.T) *seal.Sealer {
	t.Helper()

	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	require.NoError(t, err)

	sealer, err := seal.NewSealer(base64.StdEncoding.EncodeToString(raw))
	require.NoError(t, err)

	return sealer
}

func sealed(t *testing.T, sealer *seal.Sealer, id string,
	c *issued, withKey bool) *edgepb.Certificate {
	t.Helper()

	certPem, err := sealer.Seal(c.certPem, id)
	require.NoError(t, err)

	out := &edgepb.Certificate{Id: id, Pem: certPem}
	if withKey {
		out.PrivateKey, err = sealer.Seal(c.keyPem, id)
		require.NoError(t, err)
	}

	return out
}

func tlsSetting(ns string, certs ...*edgepb.Certificate) *edgepb.Setting {
	st := newSetting("tnt_1", ns)
	if len(certs) > 0 {
		st.Ingress.Tls = &edgepb.Tls{Certificates: certs}
	}

	return st
}

// chain a root, an intermediate it signs and a leaf of domain the
// intermediate signs.
func chain(t *testing.T, domain string, notAfter time.Time,
) (root, inter, leaf *issued) {
	t.Helper()

	root = issue(t, caTmpl(1, "root"), nil)
	inter = issue(t, caTmpl(2, "inter"), root)
	leaf = issue(t, leafTmpl(3, domain, notAfter), inter)

	return root, inter, leaf
}

func TestLoadCertificateServesChain(t *testing.T) {
	sealer := newTestSealer(t)
	root, inter, leaf := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	m := newSyncStore()
	m.cert.sealer = sealer
	t.Cleanup(m.cert.byDomain.Clear)

	err := m.loadCertificate(tlsSetting("tls.example.com",
		sealed(t, sealer, "cacrt_a", root, false),
		sealed(t, sealer, "cacrt_b", inter, false),
		sealed(t, sealer, "cacrt_c", leaf, true),
	))
	require.NoError(t, err)

	got, ok := m.cert.byDomain.Load("tls.example.com")
	require.True(t, ok)
	assert.Equal(t, [][]byte{leaf.cert.Raw, inter.cert.Raw},
		got.Certificate, "leaf then intermediate, no root")
}

func TestLoadCertificateDropsInvalid(t *testing.T) {
	sealer := newTestSealer(t)
	_, _, expired := chain(t, "tls.example.com", time.Now().Add(-time.Hour))
	_, _, other := chain(t, "other.example.com", time.Now().Add(time.Hour))
	_, _, valid := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	// sealed for another record: it does not open as cacrt_a
	moved := sealed(t, sealer, "cacrt_b", valid, true)
	moved.Id = "cacrt_a"

	tests := []struct {
		name     string
		giveCert *edgepb.Certificate
	}{
		{"expired", sealed(t, sealer, "cacrt_a", expired, true)},
		{"other domain", sealed(t, sealer, "cacrt_a", other, true)},
		{"no key", sealed(t, sealer, "cacrt_a", valid, false)},
		{"other aad", moved},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newSyncStore()
			m.cert.sealer = sealer
			t.Cleanup(m.cert.byDomain.Clear)
			m.cert.byDomain.Store("tls.example.com", nil)

			err := m.loadCertificate(tlsSetting("tls.example.com",
				tt.giveCert))

			require.Error(t, err)
			_, ok := m.cert.byDomain.Load("tls.example.com")
			assert.False(t, ok, "the previous certificate is dropped")
		})
	}
}

// TestLoadChecksTheCertificateAgainstTheDomain checks that the certificate
// of a setting is the one of its custom domain, not of its namespace, and
// that a setting serving none is loaded whatever its certificates.
func TestLoadChecksTheCertificateAgainstTheDomain(t *testing.T) {
	const domain = "cshop.example.com"
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, domain, time.Now().Add(time.Hour))
	_, _, other := chain(t, "other.example.com", time.Now().Add(time.Hour))

	tests := []struct {
		name       string
		giveDomain string
		giveMode   edgepb.TlsMode
		giveCert   *issued
		wantServed bool
	}{
		{"custom domain", domain, edgepb.TlsMode_TLS_MODE_TERMINATE,
			leaf, true},
		{"no custom domain", "", edgepb.TlsMode_TLS_MODE_TERMINATE,
			leaf, false},
		{"passthrough", domain, _passthrough, other, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := hostStore(t)
			m.cert.sealer = sealer
			t.Cleanup(func() { m.unload("rsrc_cert", "cshop") })
			st := nsSetting("rsrc_cert", "cshop", tt.giveDomain, tt.giveMode)
			st.Ingress.Tls = &edgepb.Tls{Certificates: []*edgepb.Certificate{
				sealed(t, sealer, "cacrt_a", tt.giveCert, true),
			}}

			m.load("rsrc_cert", st)
			assert.True(t, loadedNs(m, "cshop"))
			_, ok := m.cert.byDomain.Load(domain)
			assert.Equal(t, tt.wantServed, ok)
		})
	}
}

func TestLoadCertificateNeedsDataKey(t *testing.T) {
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	m := newSyncStore()
	t.Cleanup(m.cert.byDomain.Clear)

	err := m.loadCertificate(tlsSetting("tls.example.com",
		sealed(t, sealer, "cacrt_a", leaf, true)))

	require.ErrorIs(t, err, seal.ErrNoDataKey)
}

// securedTls the setting of securedSetting with the rule ruleId and the
// server certificate cert.
func securedTls(ns, ruleId string, cert *edgepb.Certificate,
) *edgepb.Setting {
	st := securedSetting(ns, ruleId, "srlim_1", false)
	st.Ingress.Tls = &edgepb.Tls{Certificates: []*edgepb.Certificate{cert}}

	return st
}

// TestLoadWithoutValidCertificate checks that a setting whose server
// certificate is not valid now is loaded without it, on an edge that runs
// the previous one or has just started.
func TestLoadWithoutValidCertificate(t *testing.T) {
	const ns = "tls.example.com"
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, ns, time.Now().Add(time.Hour))
	_, _, old := chain(t, ns, time.Now().Add(-time.Hour))
	valid := sealed(t, sealer, "cacrt_a", leaf, true)
	expired := sealed(t, sealer, "cacrt_a", old, true)

	tests := []struct {
		name     string
		givePrev *edgepb.Setting
	}{
		{"running", securedTls(ns, "srule_1", valid)},
		{"restarted", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newSyncStore()
			m.cert.sealer = sealer
			t.Cleanup(func() { m.unload("rsrc_1", ns) })
			if tt.givePrev != nil {
				m.load("rsrc_1", tt.givePrev)
			}

			m.load("rsrc_1", securedTls(ns, "srule_2", expired))

			require.True(t, loadedNs(m, ns))
			rule, _ := storeIds(m, ns)
			assert.Equal(t, "srule_2", rule)
			_, ok := m.cert.byDomain.Load(ns)
			assert.False(t, ok, "no certificate is served")
		})
	}
}

// TestLoadRefusesACertificateItCannotOpen checks that only a certificate
// not valid now is left out: the others still refuse the setting.
func TestLoadRefusesACertificateItCannotOpen(t *testing.T) {
	const ns = "tls.example.com"
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, ns, time.Now().Add(time.Hour))
	// sealed for another record: it does not open as cacrt_a
	moved := sealed(t, sealer, "cacrt_b", leaf, true)
	moved.Id = "cacrt_a"
	m := newSyncStore()
	m.cert.sealer = sealer
	t.Cleanup(func() { m.unload("rsrc_1", ns) })

	m.load("rsrc_1", securedTls(ns, "srule_1", moved))

	assert.False(t, loadedNs(m, ns))
}

func TestUnloadDropsCertificate(t *testing.T) {
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	m := newSyncStore()
	m.cert.sealer = sealer
	t.Cleanup(m.cert.byDomain.Clear)

	m.load("rsrc_1", tlsSetting("tls.example.com",
		sealed(t, sealer, "cacrt_a", leaf, true)))
	_, ok := m.cert.byDomain.Load("tls.example.com")
	require.True(t, ok)

	m.unload("rsrc_1", "tls.example.com")

	_, ok = m.cert.byDomain.Load("tls.example.com")
	assert.False(t, ok)
}

func TestCentralSettingCarriesCertificatesByUsage(t *testing.T) {
	m := newSyncStore()
	sink := m.CentralSink()
	cert := func(id string, usage platformpb.CaCertificateUsage,
	) *centraldatapb.Change {
		return caCertRow(t, id, usage)
	}

	const (
		server   = platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_SERVER
		client   = platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_CLIENT
		upstream = platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_UPSTREAM
		mtls     = platformpb.
				CaCertificateUsage_CA_CERTIFICATE_USAGE_UPSTREAM_CLIENT
	)

	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "tls.example.com"),
		cert("cacrt_b", server),
		cert("cacrt_a", server),
		cert("cacrt_c", client),
		cert("cacrt_d", upstream),
		cert("cacrt_e", mtls),
	}))

	st, ok := m.src.central.Load("rsrc_1")
	require.True(t, ok)
	tls := st.GetIngress().GetTls()
	assert.Equal(t, []string{"cacrt_a", "cacrt_b"},
		idsOf(tls.GetCertificates()))
	assert.Equal(t, "v1:pem-cacrt_a", tls.GetCertificates()[0].GetPem(),
		"still sealed")
	assert.Equal(t, []string{"cacrt_d"}, idsOf(tls.GetUpstreamCas()))
	assert.Equal(t, []string{"cacrt_e"},
		idsOf(tls.GetUpstreamCertificates()))
}

// caCertRow the change upserting the certificate id of rsrc_1, of usage.
func caCertRow(t *testing.T, id string, usage platformpb.CaCertificateUsage,
) *centraldatapb.Change {
	t.Helper()

	return upsertOf(t, table.PlatformCaCertificates, id,
		&platformpb.CaCertificate{
			Id: id, Owner: &typepb.Owner{ResourceId: "rsrc_1"},
			Usage: usage, Pem: "v1:pem-" + id, PrivateKey: "v1:key",
		})
}

func idsOf(certs []*edgepb.Certificate) []string {
	ids := make([]string, 0, len(certs))
	for _, c := range certs {
		ids = append(ids, c.GetId())
	}

	return ids
}
