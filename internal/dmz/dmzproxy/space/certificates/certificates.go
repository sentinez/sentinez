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

// Package certificates opens the sealed certificates of the settings: the one
// a custom domain is served with, and those its upstreams are dialed with.
package certificates

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/defense/szcrypto/certs"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// Open the certificate out of sealed valid now for domain,
// certs.ErrNoValidCertificate without one.
func Open(sealer *seal.Sealer, domain string,
	sealed []*edgepb.Certificate) (*tls.Certificate, error) {
	if sealer == nil {
		return nil, seal.ErrNoDataKey
	}

	pairs, pool, err := openAll(sealer, sealed)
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
