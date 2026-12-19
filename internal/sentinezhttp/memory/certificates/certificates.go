// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package certificates keeps the TLS certificates the edge serves, keyed by
// the custom domain of their resource (as sznormalize.ResourceDomain gives
// it); the internal domains are served the certificate of the flags.
package certificates

import (
	"crypto/tls"

	"github.com/sentinez/pkg/szdef/sznormalize"
	"github.com/sentinez/pkg/szsync"
)

var _inst = &Certificates{
	space: szsync.NewMap[string, *tls.Certificate](),
}

// New returns the process-wide certificate store.
func New() *Certificates {
	return _inst
}

// Certificates is a concurrent map of domain to certificate.
type Certificates struct {
	space *szsync.Map[string, *tls.Certificate]
}

// Store sets the certificate of domain.
func (c *Certificates) Store(domain string, cert *tls.Certificate) {
	c.space.Store(domain, cert)
}

// Load returns the certificate of domain.
func (c *Certificates) Load(domain string) (*tls.Certificate, bool) {
	return c.space.Load(domain)
}

// Delete drops the certificate of domain.
func (c *Certificates) Delete(domain string) {
	c.space.Delete(domain)
}

// Clear drops every certificate.
func (c *Certificates) Clear() {
	c.space.Clear()
}

// GetCertificate implements tls.Config.GetCertificate with SNI lookup. No
// match (or a nil store) returns nil: the handshake falls back to
// tls.Config.Certificates.
func (c *Certificates) GetCertificate(
	hello *tls.ClientHelloInfo,
) (*tls.Certificate, error) {
	if c == nil {
		return nil, nil
	}

	cert, _ := c.space.Load(sznormalize.ResourceDomain(hello.ServerName))

	return cert, nil
}
