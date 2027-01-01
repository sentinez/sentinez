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

package dmzproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// _engineHost the domain of the edges of these tests, the name of their
// certificate.
const _engineHost = "localhost"

// blockAdmin a setting of _engineHost blocking the path /admin, proxied to
// the origin at url.
func blockAdmin(url string) *edgepb.Setting {
	block := secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK

	return &edgepb.Setting{
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Domain: _engineHost,
			Locations: []*edgepb.Location{{
				Location: "/",
				ProxyPass: []*edgepb.Upstream{{
					Server:   strings.TrimPrefix(url, "http://"),
					Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
				}},
			}},
		}},
		Security: &edgepb.Security{Secrules: []*secpb.SecRule{{
			Id:     "srule_admin",
			Status: typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{OrCondition: []*secpb.AndCondition{{
				Rules: []*secpb.Rule{{Condition: &secpb.Condition{
					Source:   secpb.FieldSource_FIELD_SOURCE_PATH,
					Operator: secpb.Operator_OPERATOR_EQ,
					Value:    structpb.NewStringValue("/admin"),
				}}},
			}}},
			Action: &secpb.SecurityAction{Type: block},
		}}},
	}
}

// serveEngine serves the edge chain of st, configured by opts, on engine
// over TLS, and returns its address.
func serveEngine(t *testing.T, engine Engine, st *edgepb.Setting,
	opts ...option.Option) string {
	t.Helper()

	chain, err := NewHandler(memory.NewLocal(engine.Reverse, st),
		append([]option.Option{
			option.WithSecretKey(
				"ZW5naW5lLXRlc3Qtc2VjcmV0LWtleS0zMi1ieXRlcyE="),
			option.WithLevel(szlog.LevelFatal),
		}, opts...)...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = chain.Close() })

	lis, err := network.StdListen("127.0.0.1:0")
	require.NoError(t, err)

	engine.Server.Handle(chain.Handle)
	listenTLS(t, engine, lis)

	return lis.Addr().String()
}

// listenTLS serves engine over TLS on lis until the test ends.
func listenTLS(t *testing.T, engine Engine, lis net.Listener) {
	t.Helper()

	opts := append(engine.Options, szhttp.WithStdListener(lis),
		szhttp.WithTLSConfig(newServerTLSConfig(t)))

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = engine.Server.ListenAndServe(lis.Addr().String(), opts...)
	}()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(),
			5*time.Second)
		defer cancel()

		_ = engine.Server.Shutdown(ctx)
		_ = lis.Close()
		<-done
	})
}

// getRaw the status of a GET of target, sent as is, on a conn of its own
// to the edge at addr.
func getRaw(t *testing.T, addr, target string) int {
	t.Helper()

	dialer := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			ServerName:         _engineHost,
			NextProtos:         []string{"http/1.1"},
			InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
		},
	}
	conn, err := dialer.DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	_, err = io.WriteString(conn, "GET "+target+" HTTP/1.1\r\nHost: "+
		_engineHost+"\r\nConnection: close\r\n\r\n")
	require.NoError(t, err)

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	_ = resp.Body.Close()

	return resp.StatusCode
}

// pathTest a path sent to an edge blocking /admin.
type pathTest struct {
	name string
	give string
	want int
	// wantStd the status of the std and quic engines, when not want: the
	// mux of net/http redirects some forms before the chain.
	wantStd int
	// wantPath the upstream gets, "" when it gets nothing.
	wantPath string
}

var _pathTests = []pathTest{
	{"plain", "/admin", 403, 0, ""},
	{"escaped letter", "/%61dmin", 403, 0, ""},
	{"double slash", "//admin", 403, 307, ""},
	{"parent", "/x/../admin", 403, 307, ""},
	{"escaped parent", "/x/%2e%2e/admin", 403, 0, ""},
	{"escaped slash", "/%2Fadmin", 403, 0, ""},
	{"parent before escaped slash", "/x/..%2Fadmin", 400, 0, ""},
	{"invalid escape", "/admin%zz", 400, 0, ""},
	{"object name", "/b/a%2Fb%2F%2Fc", 200, 0, "/b/a%2Fb%2F%2Fc"},
	{"space and query", "/a%20b?q=%2F", 200, 0, "/a%20b?q=%2F"},
}

// TestEnginesMatchTheSamePath no engine sends upstream a form of a blocked
// path, nor changes the escapes of another one.
func TestEnginesMatchTheSamePath(t *testing.T) {
	engines := []struct {
		name string
		make func(*settingpb.Config) Engine
		std  bool
	}{
		{"std", Standard, true},
		{"quic", Quic, true},
		{"hertz", Hertz, false},
	}

	var got atomic.Value
	up := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			got.Store(r.RequestURI)
		}))
	t.Cleanup(up.Close)

	for _, engine := range engines {
		addr := serveEngine(t, engine.make(&settingpb.Config{}),
			blockAdmin(up.URL))

		for _, tt := range _pathTests {
			t.Run(engine.name+"/"+tt.name, func(t *testing.T) {
				got.Store("")
				want := tt.want
				if engine.std && tt.wantStd != 0 {
					want = tt.wantStd
				}

				assert.Equal(t, want, getRaw(t, addr, tt.give))
				assert.Equal(t, tt.wantPath, got.Load())
			})
		}
	}
}
