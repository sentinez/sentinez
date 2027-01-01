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

package edge

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_otherDomain = "other.example.com"

	_h1 = "HTTP/1.1"
	_h2 = "HTTP/2.0"
	_h3 = "HTTP/3.0"

	_blockClassical = `function match(ctx)
  if not ctx:tls_pqc() then return SZ_BLOCK end
end`
	_blockClassicalLogin = `function match(ctx)
  if ctx:path() == "/login" and not ctx:tls_pqc() then
    return SZ_BLOCK
  end
end`
)

// testEdge an edge serving on the loopback, a trusted proxy.
type testEdge struct {
	*SentinezEdgeServer
	ln     *listeners
	origin string
	// logged the refusals logged, once the edge closed them
	logged []string
}

// serveEdge serves on engine, over TCP and QUIC until the test ends, an
// edge with no setting yet.
func serveEdge(t *testing.T, engine string) *testEdge {
	t.Helper()

	_, files := issued(t, _testDomain)
	conf := &settingpb.Config{Flag: &settingpb.Flag{Engine: engine,
		CertFile: files.CertFile, CertKeyFile: files.KeyFile}}
	eng := newEngine(conf)
	e := &testEdge{origin: newOrigin(t)}

	// a clock that stands still: nothing is logged before the end
	now := time.Now()
	classical := newTestRefusals(&now, &e.logged)
	classical.clients = _classicalClients
	e.SentinezEdgeServer = &SentinezEdgeServer{
		engine: eng, conf: conf, classical: classical,
		memstore: memory.NewLocal(eng.Reverse),
	}

	chain, err := dmzproxy.NewHandler(e.memstore,
		option.WithSecretKey("ZW5naW5lLXRlc3Qtc2VjcmV0LWtleS0zMi1ieXRlcyE="),
		option.WithLevel(szlog.LevelFatal))
	require.NoError(t, err)
	t.Cleanup(func() { _ = chain.Close() })
	eng.Server.Handle(chain.Handle)
	e.serve(t)

	return e
}

// serve the edge until the test ends.
func (e *testEdge) serve(t *testing.T) {
	t.Helper()

	proxies, err := szhttp.ParseTrustedProxies("127.0.0.1")
	require.NoError(t, err)
	opts, tlsConf, err := e.tlsOptions(proxies)
	require.NoError(t, err)
	e.ln, err = listen("127.0.0.1:0", tlsConf)
	require.NoError(t, err)

	opts = append(append(opts, e.ln.options()...), e.engine.Options...)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = e.engine.Server.ListenAndServe(e.ln.std.Addr().String(), opts...)
	}()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(),
			5*time.Second)
		defer cancel()

		_ = e.engine.Server.Shutdown(ctx)
		e.ln.close()
		<-done
	})
}

// load the setting of domain, proxied to the origin, with a secrule of
// each of scripts.
func (e *testEdge) load(domain string, scripts ...string) {
	st := &edgepb.Setting{
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Domain: domain,
			Locations: []*edgepb.Location{{
				Location: "/",
				ProxyPass: []*edgepb.Upstream{{
					Server:   strings.TrimPrefix(e.origin, "http://"),
					Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
				}},
			}},
		}},
		Security: &edgepb.Security{},
	}
	for _, s := range scripts {
		st.Security.Secrules = append(st.Security.Secrules, &secpb.SecRule{
			Id: "srule_test", Status: typepb.Status_STATUS_ACTIVE, Script: s,
		})
	}

	e.memstore.LoadFile(st)
}

// newOrigin the url of an origin answering 200 to every request.
func newOrigin(t *testing.T) string {
	t.Helper()

	up := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(up.Close)

	return up.URL
}

// edgeClient a client of one domain of an edge, over one protocol.
type edgeClient struct {
	*http.Client
	url, domain, proto string
}

// client a client of domain over proto, its handshakes offering groups
// (nil: those of Go) and resuming sessions.
func (e *testEdge) client(t *testing.T, proto, domain string,
	groups ...tls.CurveID) *edgeClient {
	t.Helper()

	conf := &tls.Config{
		ServerName:         domain,
		CurvePreferences:   groups,
		ClientSessionCache: tls.NewLRUClientSessionCache(1),
		InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
	}

	addr := e.ln.std.Addr()
	var rt http.RoundTripper = &http.Transport{
		TLSClientConfig: conf, ForceAttemptHTTP2: proto == _h2,
	}
	if proto == _h3 {
		h3 := &http3.Transport{TLSClientConfig: conf}
		t.Cleanup(func() { _ = h3.Close() })
		addr, rt = e.ln.quic.Addr(), h3
	}

	c := &edgeClient{
		Client: &http.Client{Transport: rt, Timeout: 10 * time.Second},
		url:    "https://" + addr.String(), domain: domain, proto: proto,
	}
	t.Cleanup(c.CloseIdleConnections)

	return c
}

// get makes a GET of path, on the open connection if there is one.
func (c *edgeClient) get(t *testing.T, path string) (*http.Response, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		c.url+path, nil)
	require.NoError(t, err)
	req.Host = c.domain

	resp, err := c.Do(req)
	if err == nil {
		require.NoError(t, resp.Body.Close())
	}

	return resp, err
}

// served checks that a new connection of c gets want for path, over the
// protocol of c, and reports whether it resumed a session.
func (c *edgeClient) served(t *testing.T, path string, want int) bool {
	t.Helper()

	c.CloseIdleConnections()
	resp, err := c.get(t, path)
	require.NoError(t, err)
	assert.Equal(t, want, resp.StatusCode)
	assert.Equal(t, c.proto, resp.Proto)

	return resp.TLS.DidResume
}

// refused checks that the handshake of a new connection of c fails with
// handshake_failure.
func (c *edgeClient) refused(t *testing.T) {
	t.Helper()

	c.CloseIdleConnections()
	_, err := c.get(t, "/")
	want := "tls: handshake failure"
	if c.proto == _h3 {
		want = "CRYPTO_ERROR 0x128 (remote)"
	}
	require.ErrorContains(t, err, want)
}

// eachEdge runs test on an edge of each engine, for each protocol it
// serves.
func eachEdge(t *testing.T,
	test func(t *testing.T, e *testEdge, proto string)) {
	t.Helper()

	engines := map[string][]string{
		"std":   {_h1, _h2},
		"quic":  {_h1, _h2, _h3},
		"hertz": {_h1, _h2},
	}
	for engine, protos := range engines {
		for _, proto := range protos {
			t.Run(engine+"/"+proto, func(t *testing.T) {
				test(t, serveEdge(t, engine), proto)
			})
		}
	}
}

// TestEdgeRefusesClassicalClients a domain blocking the clients without a
// post-quantum key exchange refuses them in the handshake, though they
// come from a trusted proxy, and counts them; the others are served as
// before.
func TestEdgeRefusesClassicalClients(t *testing.T) {
	tests := []struct {
		name string
		give []tls.CurveID
		want bool
	}{
		{"defaults", nil, true},
		{"other hybrid", []tls.CurveID{tls.SecP256r1MLKEM768}, true},
		{"hybrid last", []tls.CurveID{tls.X25519,
			tls.SecP384r1MLKEM1024}, true},
		{"x25519", []tls.CurveID{tls.X25519}, false},
		{"p256 and x25519", []tls.CurveID{tls.CurveP256, tls.X25519}, false},
		// the edge has no MLKEM1024: it would pick x25519
		{"unsupported pq", []tls.CurveID{tls.MLKEM1024, tls.X25519}, false},
	}

	eachEdge(t, func(t *testing.T, e *testEdge, proto string) {
		e.load(_testDomain, _blockClassical)

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				c := e.client(t, proto, _testDomain, tt.give...)
				if !tt.want {
					c.refused(t)
					return
				}

				assert.False(t, c.served(t, "/", http.StatusOK))
				assert.True(t, c.served(t, "/", http.StatusOK), "resumed")
			})
		}

		e.classical.close()
		assert.Equal(t, []string{"edge: refused 3 handshakes of " +
			"classical clients (no post-quantum key exchange) of " +
			`"tls.example.com" in 0s`}, e.logged)
	})
}

// TestEdgeRefusesClassicalClientsOnReload the rule applies as it loads, to
// a client holding a session ticket from before it too, and no longer once
// removed. A connection opened before it gets the 403 of the chain.
func TestEdgeRefusesClassicalClientsOnReload(t *testing.T) {
	eachEdge(t, func(t *testing.T, e *testEdge, proto string) {
		e.load(_testDomain)
		c := e.client(t, proto, _testDomain, tls.X25519)
		open := e.client(t, proto, _testDomain, tls.X25519)
		c.served(t, "/", http.StatusOK)
		require.True(t, c.served(t, "/", http.StatusOK), "has a ticket")
		open.served(t, "/", http.StatusOK)

		e.load(_testDomain, _blockClassical)

		c.refused(t)
		resp, err := open.get(t, "/")
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)

		e.load(_testDomain)

		c.served(t, "/", http.StatusOK)
	})
}

// TestEdgeServesOtherClassicalClients neither another domain of the edge
// nor a domain whose rule has one more condition refuses a handshake.
func TestEdgeServesOtherClassicalClients(t *testing.T) {
	eachEdge(t, func(t *testing.T, e *testEdge, proto string) {
		e.load(_testDomain, _blockClassical)
		e.load(_otherDomain, _blockClassicalLogin)
		c := e.client(t, proto, _otherDomain, tls.X25519)

		c.served(t, "/", http.StatusOK)
		c.served(t, "/login", http.StatusForbidden)

		e.classical.close()
		assert.Empty(t, e.logged)
	})
}
