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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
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

// servedCert the certificate r serves the clients asking for serverName, nil
// when it is the one of the flags.
func servedCert(t *testing.T, r *Registry, serverName string) *tls.Certificate {
	t.Helper()

	cert, err := r.GetCertificate(&tls.ClientHelloInfo{
		ServerName: serverName,
	})
	require.NoError(t, err)

	return cert
}

func TestLoadCertificateServesChain(t *testing.T) {
	sealer := newTestSealer(t)
	root, inter, leaf := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	r, _ := upstreamRegistry(sealer)

	r.load("rsrc_1", tlsSetting("tls.example.com",
		sealed(t, sealer, "cacrt_a", root, false),
		sealed(t, sealer, "cacrt_b", inter, false),
		sealed(t, sealer, "cacrt_c", leaf, true),
	))

	got := servedCert(t, r, "tls.example.com")
	require.NotNil(t, got)
	assert.Equal(t, [][]byte{leaf.cert.Raw, inter.cert.Raw},
		got.Certificate, "leaf then intermediate, no root")
}

// TestGetCertificateOfTheServerName checks the names a certificate is served
// to: the custom domain of its namespace alone.
func TestGetCertificateOfTheServerName(t *testing.T) {
	const domain = "shop.example.com"
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, domain, time.Now().Add(time.Hour))
	r := hostRegistry(t, nsSetting("rsrc_other", "other", "other.example.com",
		edgepb.TlsMode_TLS_MODE_TERMINATE))
	r.builder.Sealer = sealer
	st := nsSetting("rsrc_cert", "cshop", domain,
		edgepb.TlsMode_TLS_MODE_TERMINATE)
	st.Ingress.Tls = &edgepb.Tls{Certificates: []*edgepb.Certificate{
		sealed(t, sealer, "cacrt_a", leaf, true),
	}}
	r.load("rsrc_cert", st)

	tests := []struct {
		name     string
		giveName string
		want     bool
	}{
		{"custom domain", domain, true},
		{"case and dot", "Shop.Example.Com.", true},
		{"internal domain", "cshop." + _edgeDomain, false},
		{"another namespace", "other.example.com", false},
		{"unknown domain", "www.example.com", false},
		{"no server name", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				servedCert(t, r, tt.giveName) != nil)
		})
	}
}

// TestLoadRefusesACertificate checks that only a certificate not valid now
// is left out (TestLoadWithoutValidCertificate): the others, which the edge
// cannot open or serve, refuse the setting.
func TestLoadRefusesACertificate(t *testing.T) {
	const ns = "tls.example.com"
	sealer := newTestSealer(t)
	_, _, valid := chain(t, ns, time.Now().Add(time.Hour))
	// sealed for another record: it does not open as cacrt_a
	moved := sealed(t, sealer, "cacrt_b", valid, true)
	moved.Id = "cacrt_a"

	tests := []struct {
		name       string
		giveSealer *seal.Sealer
		giveCert   *edgepb.Certificate
		wantReason string
	}{
		{"other aad", sealer, moved, "cacrt_a"},
		{"no data key", nil, sealed(t, sealer, "cacrt_a", valid, true),
			seal.ErrNoDataKey.Error()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := upstreamRegistry(tt.giveSealer)

			r.load("rsrc_1", securedTls(ns, "srule_1", tt.giveCert))

			assert.False(t, loadedNs(r, ns))
			reason, _ := r.failures.Load("rsrc_1")
			assert.Contains(t, reason, tt.wantReason)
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
			r := hostRegistry(t)
			r.builder.Sealer = sealer
			st := nsSetting("rsrc_cert", "cshop", tt.giveDomain, tt.giveMode)
			st.Ingress.Tls = &edgepb.Tls{Certificates: []*edgepb.Certificate{
				sealed(t, sealer, "cacrt_a", tt.giveCert, true),
			}}

			r.load("rsrc_cert", st)
			assert.True(t, loadedNs(r, "cshop"))
			assert.Equal(t, tt.wantServed, servedCert(t, r, domain) != nil)
		})
	}
}

// securedTls the setting of securedSetting with the rule ruleId and the
// server certificate cert.
func securedTls(ns, ruleId string, cert *edgepb.Certificate,
) *edgepb.Setting {
	st := securedSetting(ns, ruleId, "srlim_1", false)
	st.Ingress.Tls = &edgepb.Tls{Certificates: []*edgepb.Certificate{cert}}

	return st
}

// TestLoadWithoutValidCertificate checks that a setting none of whose server
// certificates is valid now is loaded without one, on an edge that runs the
// previous one or has just started.
func TestLoadWithoutValidCertificate(t *testing.T) {
	const ns = "tls.example.com"
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, ns, time.Now().Add(time.Hour))
	_, _, old := chain(t, ns, time.Now().Add(-time.Hour))
	_, _, other := chain(t, "other.example.com", time.Now().Add(time.Hour))
	running := securedTls(ns, "srule_1",
		sealed(t, sealer, "cacrt_a", leaf, true))

	tests := []struct {
		name     string
		givePrev *edgepb.Setting
		giveCert *edgepb.Certificate
	}{
		{"expired, running", running,
			sealed(t, sealer, "cacrt_a", old, true)},
		{"expired, restarted", nil, sealed(t, sealer, "cacrt_a", old, true)},
		{"other domain", running, sealed(t, sealer, "cacrt_a", other, true)},
		{"no key", running, sealed(t, sealer, "cacrt_a", leaf, false)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := upstreamRegistry(sealer)
			if tt.givePrev != nil {
				r.load("rsrc_1", tt.givePrev)
				require.NotNil(t, servedCert(t, r, ns))
			}

			r.load("rsrc_1", securedTls(ns, "srule_2", tt.giveCert))
			require.True(t, loadedNs(r, ns))
			rule, _ := storeIds(r, ns)
			assert.Equal(t, "srule_2", rule)
			assert.Nil(t, servedCert(t, r, ns), "no certificate is served")
		})
	}
}

func TestUnloadDropsCertificate(t *testing.T) {
	sealer := newTestSealer(t)
	_, _, leaf := chain(t, "tls.example.com", time.Now().Add(time.Hour))
	r, _ := upstreamRegistry(sealer)

	r.load("rsrc_1", tlsSetting("tls.example.com",
		sealed(t, sealer, "cacrt_a", leaf, true)))
	require.NotNil(t, servedCert(t, r, "tls.example.com"))

	r.unload("rsrc_1", "tls.example.com")

	assert.Nil(t, servedCert(t, r, "tls.example.com"))
}

func TestCentralSettingCarriesCertificatesByUsage(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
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

	st, ok := r.src.Central.Load("rsrc_1")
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
