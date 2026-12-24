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

package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReverseProxyKeepsEdgeHeaders the upstream gets the headers the edge
// set, though the client names them in Connection, and not the ones of the
// client it names.
func TestReverseProxyKeepsEdgeHeaders(t *testing.T) {
	var got http.Header
	origin := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))
	t.Cleanup(origin.Close)

	proxy, err := httpx.NewReverseProxy(origin.URL,
		network.StandardTransporter(szhttp.ReverseOptions{}))
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "http://a.example/", nil)
	req.Header["Connection"] = []string{"X-Edge-Secret, X-Mine",
		"x-real-ip"}
	req.Header.Set("X-Mine", "1")
	req.Header.Set("X-Real-Ip", "203.0.113.9")

	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})
	econtext.SetUpstreamHeader(ctx, "X-Edge-Secret", "s3cret")
	econtext.SetUpstreamHeader(ctx, "X-Real-IP", "192.0.2.1")
	proxy.Serve(ctx)

	assert.Equal(t, "s3cret", got.Get("X-Edge-Secret"))
	assert.Equal(t, "192.0.2.1", got.Get("X-Real-Ip"))
	assert.NotContains(t, got, "X-Mine")
	assert.NotContains(t, got, "Connection")
}
