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

package network

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _transports the transports of the reverse proxies of the engines.
var _transports = map[string]func(szhttp.ReverseOptions) http.RoundTripper{
	"standard": StandardTransporter,
	"alt-svc": func(opts szhttp.ReverseOptions) http.RoundTripper {
		return NewAltSvcTransport(opts)
	},
}

// clientCert a self-signed client certificate, and the pool trusting it.
func clientCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "edge"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl,
		&key.PublicKey, key)
	require.NoError(t, err)

	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key,
		Leaf: leaf}, pool
}

// mtlsUpstream an https server asking for a client certificate of clients,
// and the pool trusting its own certificate.
func mtlsUpstream(t *testing.T, clients *x509.CertPool,
) (*httptest.Server, *x509.CertPool) {
	t.Helper()

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	srv.TLS = &tls.Config{
		ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs:  clients,
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())

	return srv, roots
}

func TestTransportDialsUpstreamWithMTLS(t *testing.T) {
	cert, clients := clientCert(t)
	srv, roots := mtlsUpstream(t, clients)

	tests := []struct {
		name     string
		giveConf *tls.Config
		wantOk   bool
	}{
		{"system roots", nil, false},
		{"own CA, no client certificate",
			&tls.Config{RootCAs: roots}, false},
		{"own CA and client certificate", &tls.Config{
			RootCAs: roots, Certificates: []tls.Certificate{cert},
		}, true},
	}

	for kind, newTransport := range _transports {
		for _, tt := range tests {
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				err := get(newTransport(szhttp.ReverseOptions{
					TLS: tt.giveConf,
				}), srv.URL)

				assert.Equal(t, tt.wantOk, err == nil, "err: %v", err)
			})
		}
	}
}

// get sends a GET to url with tr.
func get(tr http.RoundTripper, url string) error {
	resp, err := (&http.Client{Transport: tr}).Get(url)
	if err != nil {
		return err
	}

	return resp.Body.Close()
}

// countingOrigin an http origin answering after hold, so the requests sent
// together are in flight together, and counting the connections it
// accepts.
func countingOrigin(t *testing.T, hold time.Duration,
) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var accepted atomic.Int32

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(hold)
			w.WriteHeader(http.StatusNoContent)
		}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			accepted.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)

	return srv, &accepted
}

// burst sends n GETs to url with tr at once, and returns once they are
// answered; the errors are joined.
func burst(tr http.RoundTripper, url string, n int) error {
	var (
		wg   sync.WaitGroup
		errs = make([]error, n)
	)

	for i := range n {
		wg.Go(func() { errs[i] = get(tr, url) })
	}
	wg.Wait()

	return errors.Join(errs...)
}

func TestTransportBoundsAndReusesConnections(t *testing.T) {
	const (
		maxConns = 4
		requests = 32
	)

	for kind, newTransport := range _transports {
		t.Run(kind, func(t *testing.T) {
			srv, accepted := countingOrigin(t, 10*time.Millisecond)
			tr := newTransport(szhttp.ReverseOptions{MaxConns: maxConns})

			require.NoError(t, burst(tr, srv.URL, requests))
			first := accepted.Load()
			require.NoError(t, burst(tr, srv.URL, requests))

			assert.LessOrEqual(t, first, int32(maxConns), "bounded")
			assert.Equal(t, first, accepted.Load(),
				"the next burst reuses the idle connections")
		})
	}
}
