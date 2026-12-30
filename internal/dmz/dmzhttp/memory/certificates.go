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
	"fmt"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/defense/szcrypto/certs"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// newSealer the sealer of SZ_DATA_KEY, nil when it is not set: the edge
// then serves no certificate of centraldata.
func newSealer(conf *settingpb.Config) (*seal.Sealer, error) {
	key := conf.Get(settingpb.Sz_SZ_DATA_KEY)
	if key == "" {
		return nil, nil
	}

	return seal.NewSealer(key)
}

// loadCertificate stores the certificate s serves for its custom domain;
// a setting without one, or whose certificates fail, drops the previous
// one.
func (m *Memory) loadCertificate(s *edgepb.Setting) error {
	cert, err := m.buildCertificate(s)
	m.swapCertificate(s.GetIngress().GetResource().GetDomain(), cert)

	return err
}

// buildCertificate the certificate s serves for its custom domain, stored
// nowhere; nil when s has none or its certificates fail, and without a
// custom domain or in passthrough mode, which serve none.
func (m *Memory) buildCertificate(s *edgepb.Setting,
) (*tls.Certificate, error) {
	res := s.GetIngress().GetResource()
	sealed := s.GetIngress().GetTls().GetCertificates()
	if len(sealed) == 0 || res.GetDomain() == "" ||
		res.GetTlsMode() == _passthrough {
		return nil, nil
	}

	return m.openCertificate(res.GetDomain(), sealed)
}

// swapCertificate replaces the certificate of the custom domain with
// cert; nil removes it. The internal domains are served the certificate
// of the flags: without a custom domain, cert is stored nowhere.
func (m *Memory) swapCertificate(domain string, cert *tls.Certificate) {
	if domain == "" {
		return
	}

	if cert == nil {
		m.cert.byDomain.Delete(domain)
		return
	}

	m.cert.byDomain.Store(domain, cert)
	szlog.Debugf("edge: certificate of %s loaded", domain)
}

// openCertificate the certificate out of sealed valid now for domain.
func (m *Memory) openCertificate(domain string, sealed []*edgepb.Certificate,
) (*tls.Certificate, error) {
	if m.cert.sealer == nil {
		return nil, seal.ErrNoDataKey
	}

	pairs, pool, err := openAll(m.cert.sealer, sealed)
	if err != nil {
		return nil, err
	}

	return certs.Pick(domain, pairs, pool)
}

// openAll opens sealed: the key pairs, and the certificates without a key.
func openAll(sealer *seal.Sealer, sealed []*edgepb.Certificate,
) ([]tls.Certificate, []*x509.Certificate, error) {
	var (
		pairs []tls.Certificate
		pool  []*x509.Certificate
	)

	for _, c := range sealed {
		certPem, err := sealer.Open(c.GetPem(), c.GetId())
		if err != nil {
			return nil, nil, fmt.Errorf("%s: pem: %w", c.GetId(), err)
		}

		if c.GetPrivateKey() == "" {
			if x := certs.Parse(certPem); x != nil {
				pool = append(pool, x)
			}

			continue
		}

		pair, err := openPair(sealer, c, certPem)
		if err != nil {
			return nil, nil, err
		}

		pairs = append(pairs, pair)
	}

	return pairs, pool, nil
}

func openPair(sealer *seal.Sealer, c *edgepb.Certificate, certPem string,
) (tls.Certificate, error) {
	keyPem, err := sealer.Open(c.GetPrivateKey(), c.GetId())
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("%s: key: %w", c.GetId(), err)
	}

	pair, err := tls.X509KeyPair([]byte(certPem), []byte(keyPem))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("%s: %w", c.GetId(), err)
	}

	return pair, nil
}
