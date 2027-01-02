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

package handlers

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/contrib/httphz"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// edgeClient sends requests to an edge of serveOn.
type edgeClient struct {
	base string
	rt   http.RoundTripper
}

// _engines the engines of serveOn, by the HTTP version of the client.
var _engines = []string{"std", "hertz", "hertz h2", "quic"}

// serveOn serves the chain of serveEdge on engine, one of _engines.
func serveOn(t *testing.T, engine string, origin http.HandlerFunc,
	change ...func(*edgepb.Setting)) edgeClient {
	t.Helper()

	switch engine {
	case "std":
		base, _ := serveEdge(t, origin, change...)

		return edgeClient{base: base, rt: http.DefaultTransport}
	case "quic":
		return serveQuic(t, origin, change...)
	default:
		return serveHertz(t, engine == "hertz h2", origin, change...)
	}
}

// edgeTLS the TLS configs of an edge and of its client.
func edgeTLS() (*tls.Config, *tls.Config) {
	certs := httptest.NewTLSServer(nil)
	certs.Close()

	return &tls.Config{Certificates: certs.TLS.Certificates},
		&tls.Config{
			ServerName:         _servedHost,
			InsecureSkipVerify: true, //nolint:gosec // self-signed cert
		}
}

func serveHertz(t *testing.T, h2 bool, origin http.HandlerFunc,
	change ...func(*edgepb.Setting)) edgeClient {
	t.Helper()

	chain, _ := newServedChain(t, httphz.AcceptReverse, origin, change...)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server, client := edgeTLS()
	srv := httphz.NewServer(&settingpb.Config{})
	srv.Handle(chain.Handle)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.ListenAndServe(lis.Addr().String(),
			szhttp.WithStdListener(lis), szhttp.WithTLSConfig(server),
			szhttp.WithOnStdConnect(
				func(ctx context.Context, _ net.Conn) context.Context {
					return ctx
				}))
	}()

	// the proxy to a plain upstream leaves its scheme on an HTTP/1.1 conn:
	// the next requests of it have another key, so one request each
	rt := &http.Transport{TLSClientConfig: client, ForceAttemptHTTP2: h2,
		DisableKeepAlives: !h2}
	t.Cleanup(func() {
		rt.CloseIdleConnections()
		_ = lis.Close()
		<-done
	})

	return edgeClient{base: "https://" + lis.Addr().String(), rt: rt}
}

// serveQuic serves over HTTP/3, the contexts and the proxies being the ones
// of the quic engine.
func serveQuic(t *testing.T, origin http.HandlerFunc,
	change ...func(*edgepb.Setting)) edgeClient {
	t.Helper()

	chain, _ := newServedChain(t, stdhttpx.AcceptReverse, origin, change...)
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)

	server, client := edgeTLS()
	srv := &http3.Server{
		Handler:   stdhttpx.Convert(chain.Handle, szhttp.TrustedProxies{}),
		TLSConfig: http3.ConfigureTLSConfig(server),
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(conn)
	}()

	rt := &http3.Transport{TLSClientConfig: client}
	t.Cleanup(func() {
		_ = rt.Close()
		_ = srv.Close()
		_ = conn.Close()
		<-done
	})

	return edgeClient{base: "https://" + conn.LocalAddr().String(), rt: rt}
}

// get a GET of path with body, if any, and the headers h: the response and
// its body, then whether the cache answered, as "page HIT".
func (c edgeClient) get(t *testing.T, path, body string, h http.Header,
) (*http.Response, string) {
	t.Helper()

	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		c.base+path, r)
	require.NoError(t, err)
	req.Host = _servedHost
	// one of its own, so that the transport adds none
	req.Header.Set("Accept-Encoding", "gzip")
	for k, v := range h {
		req.Header[k] = v
	}

	resp, err := c.rt.RoundTrip(req)
	require.NoError(t, err)

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp, strings.TrimSpace(
		string(got) + " " + resp.Header.Get("X-Cache"))
}

// reflecting an origin answering by the parts of a GET a client chooses
// beside its URL, as frameworks do.
func reflecting(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	got := string(body)
	for _, k := range []string{"X-Forwarded-Host", "X-Forwarded-Proto",
		"Forwarded", "X-Original-Url", "X-Http-Method-Override"} {
		got += strings.Join(r.Header.Values(k), ",")
	}

	if strings.Contains(
		strings.Join(r.Header.Values("Accept-Encoding"), ","), "br") {
		got += "br"
	}

	_, _ = io.WriteString(w, "["+got+"]")
}

// TestCacheIsNotPoisoned checks what a client sends beside the URL, which
// the origin answers by, does not reach the others, and that the requests
// a proxy in front of the edge marks all the same are still cached.
//
//nolint:funlen
func TestCacheIsNotPoisoned(t *testing.T) {
	tests := []struct {
		name       string
		giveBody   string
		giveHeader http.Header
		want       string
		// wantAgain what the same request gets next
		wantAgain string
	}{
		{"body", "evil", nil, "[evil]", "[evil]"},
		{"method override", "",
			http.Header{"X-Http-Method-Override": {"DELETE"}},
			"[DELETE]", "[DELETE]"},
		{"forwarded host", "",
			http.Header{"X-Forwarded-Host": {"evil.example"}},
			"[evil.example]", "[evil.example] HIT"},
		{"forwarded proto", "", http.Header{"X-Forwarded-Proto": {"http"}},
			"[http]", "[http] HIT"},
		{"forwarded", "", http.Header{"Forwarded": {"host=evil"}},
			"[host=evil]", "[host=evil] HIT"},
		{"original url", "", http.Header{"X-Original-Url": {"/admin"}},
			"[/admin]", "[/admin] HIT"},
	}

	for _, engine := range _engines {
		edge := serveOn(t, engine, reflecting)
		for i, tt := range tests {
			t.Run(engine+"/"+tt.name, func(t *testing.T) {
				path := "/" + string(rune('a'+i))

				_, got := edge.get(t, path, tt.giveBody, tt.giveHeader)
				assert.Equal(t, tt.want, got)
				_, got = edge.get(t, path, "", nil)
				assert.Equal(t, "[]", got, "the victim")
				_, got = edge.get(t, path, tt.giveBody, tt.giveHeader)
				assert.Equal(t, tt.wantAgain, got)
				_, got = edge.get(t, path, "", nil)
				assert.Equal(t, "[] HIT", got, "the next victim")
			})
		}
	}
}

// TestCacheKeysEveryAcceptEncoding checks the response to a request of two
// Accept-Encoding lines is not served to one of the first line alone (#716).
func TestCacheKeysEveryAcceptEncoding(t *testing.T) {
	// over HTTP/2, hertz keeps the last line only, for the upstream too
	for _, engine := range []string{"std", "hertz", "quic"} {
		t.Run(engine, func(t *testing.T) {
			edge := serveOn(t, engine, reflecting)
			two := http.Header{"Accept-Encoding": {"gzip", "br"}}
			joined := http.Header{"Accept-Encoding": {"gzip,br"}}

			_, got := edge.get(t, "/", "", two)
			assert.Equal(t, "[br]", got)
			_, got = edge.get(t, "/", "", nil)
			assert.Equal(t, "[]", got)
			_, got = edge.get(t, "/", "", joined)
			assert.Equal(t, "[br] HIT", got, "the same list")
		})
	}
}

// corsScript a script hooking stage, which sets the Origin of the request
// as the one the response allows.
func corsScript(stage string) func(*edgepb.Setting) {
	return func(st *edgepb.Setting) {
		st.Scripting = &edgepb.Scripting{Scripts: []*edgepb.Script{{
			Id: "cors", Source: "---@stage http." + stage +
				"\nfunction cors(ctx)\n" +
				`if ctx:has_header("Origin") then ` +
				`ctx:set_response_header("Access-Control-Allow-Origin", ` +
				`ctx:header("Origin")) end` + "\nend",
		}}}
	}
}

// TestCacheKeepsNoScriptedResponseHeader checks a response header a script
// sets is the one of its request only, on a miss and on a hit (#727).
//
//nolint:funlen
func TestCacheKeepsNoScriptedResponseHeader(t *testing.T) {
	tests := []struct {
		giveStage string
		// wantSet whether every engine sends it: std and quic may have
		// sent the response before a response hook
		wantSet   bool
		wantAgain string
	}{
		{"request/caching", true, "[] HIT"},
		{"request/router", true, "[]"},
		{"response/router", false, "[]"},
	}

	for _, engine := range _engines {
		for _, tt := range tests {
			t.Run(engine+"/"+tt.giveStage, func(t *testing.T) {
				edge := serveOn(t, engine, reflecting,
					corsScript(tt.giveStage))
				for i, origin := range []string{"https://evil.example",
					"https://app.example", "https://app.example"} {
					resp, got := edge.get(t, "/", "",
						http.Header{"Origin": {origin}})

					allowed := resp.Header.Values(
						"Access-Control-Allow-Origin")
					if tt.wantSet || len(allowed) > 0 {
						assert.Equal(t, []string{origin}, allowed)
					}
					if i > 0 {
						assert.Equal(t, tt.wantAgain, got)
					}
				}

				// one the script sets nothing for
				resp, _ := edge.get(t, "/", "", nil)
				assert.Empty(t, resp.Header.Values(
					"Access-Control-Allow-Origin"))
			})
		}
	}
}

// TestCacheKeepsTheOriginHeaderAScriptSets checks a header both the origin
// and a hook of the caching stage set is stored as the origin sent it, and
// that the Cache-Control of a hook keeps the response out of the cache.
func TestCacheKeepsTheOriginHeaderAScriptSets(t *testing.T) {
	script := func(st *edgepb.Setting) {
		st.Scripting = &edgepb.Scripting{Scripts: []*edgepb.Script{{
			Id: "frame", Source: "---@stage http.request/caching\n" +
				"function frame(ctx)\n" +
				`if ctx:path() == "/private" then ` +
				`ctx:set_response_header("Cache-Control", "no-store") end` +
				"\n" + `if ctx:has_header("X-Frame") then ` +
				`ctx:set_response_header("X-Frame-Options", "DENY") end` +
				"\nend",
		}}}
	}
	origin := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		_, _ = io.WriteString(w, "page")
	}

	for _, engine := range _engines {
		t.Run(engine, func(t *testing.T) {
			edge := serveOn(t, engine, origin, script)

			_, got := edge.get(t, "/", "", http.Header{"X-Frame": {"1"}})
			assert.Equal(t, "page", got)
			resp, got := edge.get(t, "/", "", nil)
			assert.Equal(t, "page HIT", got)
			assert.Equal(t, []string{"DENY"},
				resp.Header.Values("X-Frame-Options"))

			for range 2 {
				resp, got = edge.get(t, "/private", "", nil)
				assert.Equal(t, "page", got)
				assert.Equal(t, "no-store",
					resp.Header.Get("Cache-Control"))
			}
		})
	}
}
