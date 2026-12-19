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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"

	"github.com/sentinez/core/modules/szcrypto/certs"
	"github.com/sentinez/pkg/szsecurity/szseal"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// _upstreamMinVersion the oldest TLS the edge dials an upstream with.
const _upstreamMinVersion = tls.VersionTLS12

// errNoCertificate a pem without a certificate.
var errNoCertificate = errors.New("no certificate in pem")

// upstreamTLS the TLS config the edge dials the HTTPS upstreams of s with:
// its CAs in place of the system ones, and its client certificate (mTLS).
// nil when s has neither, or dials its upstreams in plain HTTP
// (terminate): the defaults of the transport.
func (m *Memory) upstreamTLS(s *edgepb.Setting) (*tls.Config, error) {
	t := s.GetIngress().GetTls()
	cas, clients := t.GetUpstreamCas(), t.GetUpstreamCertificates()
	if len(cas) == 0 && len(clients) == 0 || s.GetIngress().GetResource().
		GetTlsMode() == edgepb.TlsMode_TLS_MODE_TERMINATE {
		return nil, nil
	}

	if m.cert.sealer == nil {
		return nil, szseal.ErrNoDataKey
	}

	conf := &tls.Config{MinVersion: _upstreamMinVersion}

	var err error
	if len(cas) != 0 {
		if conf.RootCAs, err = openRoots(m.cert.sealer, cas); err != nil {
			return nil, err
		}
	}

	if len(clients) != 0 {
		cert, err := openClientCertificate(m.cert.sealer, clients)
		if err != nil {
			return nil, err
		}

		conf.Certificates = []tls.Certificate{*cert}
	}

	return conf, nil
}

// openRoots the pool of the CAs cas.
func openRoots(sealer *szseal.Sealer, cas []*edgepb.Certificate,
) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	for _, c := range cas {
		certPem, err := sealer.Open(c.GetPem(), c.GetId())
		if err != nil {
			return nil, fmt.Errorf("%s: pem: %w", c.GetId(), err)
		}

		ca := certs.Parse(certPem)
		if ca == nil {
			return nil, fmt.Errorf("%s: %w", c.GetId(), errNoCertificate)
		}

		pool.AddCert(ca)
	}

	return pool, nil
}

// openClientCertificate the client certificate out of sealed, with the
// chain of its issuers.
func openClientCertificate(sealer *szseal.Sealer,
	sealed []*edgepb.Certificate) (*tls.Certificate, error) {
	pairs, pool, err := openAll(sealer, sealed)
	if err != nil {
		return nil, err
	}

	return certs.PickClient(pairs, pool)
}
