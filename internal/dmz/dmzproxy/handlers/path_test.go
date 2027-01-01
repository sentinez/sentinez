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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockAdmin a setting of _servedHost blocking the path /admin, proxied to
// the origin at url.
func blockAdmin(url string) *edgepb.Setting {
	st := benchSetting(_servedHost, &edgepb.Security{
		Secrules: []*secpb.SecRule{secRule("srule_admin", pathIs("/admin"),
			secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK)},
	})
	st.Ingress.Resource.Locations[0].ProxyPass[0].Server =
		strings.TrimPrefix(url, "http://")

	return st
}

// serveAdmin the handler of the std and quic servers, the chain of
// blockAdmin behind their mux, and the request URI its origin last got.
func serveAdmin(t *testing.T) (http.Handler, *string) {
	t.Helper()

	var got string
	up := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			got = r.RequestURI
		}))
	t.Cleanup(up.Close)

	chain, err := New(
		memory.NewLocal(stdhttpx.AcceptReverse, blockAdmin(up.URL)),
		option.WithSecretKey(_benchKey), option.WithLevel(szlog.LevelFatal))
	require.NoError(t, err)
	t.Cleanup(func() { _ = chain.Close() })

	mux := http.NewServeMux()
	mux.Handle("/", stdhttpx.Convert(chain.Handle, szhttp.TrustedProxies{}))

	return mux, &got
}

// TestPathForms the forms of a path an upstream may resolve to /admin meet
// the rule on it, and the escapes of the others reach the upstream.
func TestPathForms(t *testing.T) {
	const get, connect = http.MethodGet, http.MethodConnect

	tests := []struct {
		name       string
		giveMethod string
		givePath   string
		wantStatus int
		wantPath   string // the upstream gets, "" when it gets nothing
	}{
		{"plain", get, "/admin", 403, ""},
		{"escaped letter", get, "/%61dmin", 403, ""},
		{"escaped parent", get, "/x/%2e%2e/admin", 403, ""},
		{"half escaped parent", get, "/x/.%2E/admin", 403, ""},
		{"escaped self", get, "/%2e/admin", 403, ""},
		{"escaped slash", get, "/%2Fadmin", 403, ""},
		{"connect", connect, "/x/../admin", 403, ""},
		{"connect double slash", connect, "//admin", 403, ""},
		{"parent after escaped slash", get, "/x%2F../admin", 400, ""},
		{"parent before escaped slash", get, "/x/..%2Fadmin", 400, ""},
		{"object name", get, "/b/a%2Fb%2F%2Fc", 200, "/b/a%2Fb%2F%2Fc"},
		{"resolved", get, "/x/%2e%2e/a%2Fb", 200, "/a%2Fb"},
		{"dots in a name", get, "/a/..b/c...", 200, "/a/..b/c..."},
	}

	edge, got := serveAdmin(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, path := servePath(edge, got, tt.giveMethod, tt.givePath)

			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantPath, path)
		})
	}
}

// servePath the status edge answers a request of path with, and what its
// origin got, noted in got.
func servePath(edge http.Handler, got *string, method, path string) (int,
	string) {
	*got = ""
	req := httptest.NewRequest(method, path, nil)
	req.Host = _servedHost
	rec := httptest.NewRecorder()

	edge.ServeHTTP(rec, req)

	return rec.Code, *got
}
