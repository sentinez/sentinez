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

package dmzproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamingOrigin an origin answering in chunks: a page to cache, one
// leaking an SQL error, and events without end.
func streamingOrigin(t *testing.T) *httptest.Server {
	t.Helper()

	up := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			kind, body := "text/html", "page"
			switch r.URL.Path {
			case "/page":
				w.Header().Set("Cache-Control", "public, max-age=60")
			case "/leak":
				body = "You have an error in your SQL syntax; check the " +
					"manual that corresponds to your MySQL server version"
			case "/events":
				kind, body = "text/event-stream", "data: 1\n\n"
			}
			w.Header().Set("Content-Type", kind)
			_ = http.NewResponseController(w).Flush()
			_, _ = io.WriteString(w, body)
			_ = http.NewResponseController(w).Flush()

			if r.URL.Path == "/events" {
				<-r.Context().Done()
			}
		}))
	t.Cleanup(up.Close)

	return up
}

// cacheAndInspect serves the origin at url, every response looked up in the
// cache and inspected by the WAF.
func cacheAndInspect(url string) *edgepb.Setting {
	st := blockAdmin(url)
	st.Delivery = &edgepb.Delivery{Cdn: []*deliverypb.CDN{{
		Rule: &deliverypb.CDNRule{
			Id:     "cdn_all",
			Status: typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}}},
		},
	}}}
	st.Security.Ruleset = &secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs: &secpb.Crs{
			Mode:      secpb.EngineMode_ENGINE_MODE_ON,
			Threshold: &secpb.AnomalyThreshold{Outbound: 4},
			Categories: []secpb.Category{
				secpb.Category_CATEGORY_DATA_LEAKAGES_SQL},
		},
	}

	return st
}

// firstLine the status, the X-Cache header and the first line of the body of
// a GET of path, which it does not wait the end of.
func firstLine(t *testing.T, addr, path string) (int, string, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://"+addr+path, nil)
	require.NoError(t, err)
	req.Host = _engineHost

	resp, err := (&http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			ServerName:         _engineHost,
			InsecureSkipVerify: true, //nolint:gosec // test cert
		},
	}).RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	line, _ := bufio.NewReader(resp.Body).ReadString('\n')

	return resp.StatusCode, resp.Header.Get("X-Cache"), line
}

// TestEnginesReadStreamedResponses the cache and the WAF read a response
// the upstream streams, and one without end still streams through them.
func TestEnginesReadStreamedResponses(t *testing.T) {
	up := streamingOrigin(t)
	engines := map[string]func(*settingpb.Config) Engine{
		"std": Standard, "quic": Quic, "hertz": Hertz,
	}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			addr := serveEngine(t, engine(&settingpb.Config{}),
				cacheAndInspect(up.URL))

			status, _, body := firstLine(t, addr, "/page")
			assert.Equal(t, http.StatusOK, status)
			assert.Equal(t, "page", body)

			assert.Eventually(t, func() bool {
				_, cache, body := firstLine(t, addr, "/page")
				return cache == "HIT" && body == "page"
			}, 2*time.Second, 20*time.Millisecond)

			status, _, _ = firstLine(t, addr, "/leak")
			assert.Equal(t, http.StatusForbidden, status)

			status, _, body = firstLine(t, addr, "/events")
			assert.Equal(t, http.StatusOK, status)
			assert.Equal(t, "data: 1\n", body)
		})
	}
}
