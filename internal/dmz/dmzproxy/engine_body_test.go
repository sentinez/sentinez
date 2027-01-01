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
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// inspectBodies the setting of blockAdmin, the CRS inspecting the request
// bodies.
func inspectBodies(url string) *edgepb.Setting {
	st := blockAdmin(url)
	st.Security.Ruleset = &secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs: &secpb.Crs{
			Mode:       secpb.EngineMode_ENGINE_MODE_ON,
			Categories: []secpb.Category{secpb.Category_CATEGORY_SQLI},
			Request:    &secpb.RequestPolicy{BodyAccess: true},
		},
	}

	return st
}

// postChunked the status of a POST of body, its length not declared, on a
// conn of its own to the edge at addr.
func postChunked(t *testing.T, addr, contentType, body string) int {
	t.Helper()

	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig: &tls.Config{
				ServerName:         _engineHost,
				InsecureSkipVerify: true, //nolint:gosec // test cert
			},
		},
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"https://"+addr+"/api", io.MultiReader(strings.NewReader(body)))
	require.NoError(t, err)
	req.Host = _engineHost
	req.Header.Set("Content-Type", contentType)

	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()

	return resp.StatusCode
}

// TestEnginesLimitTheInspectedBody every engine refuses a body of more
// than the WAF inspects, and sends a large file upstream whole.
func TestEnginesLimitTheInspectedBody(t *testing.T) {
	const upstreamGotNone = -1

	var got atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			n, _ := io.Copy(io.Discard, r.Body)
			got.Store(n)
		}))
	t.Cleanup(up.Close)

	long := strings.Repeat("a", 1<<20)
	file := "--x\r\nContent-Disposition: form-data; name=\"f\"; " +
		"filename=\"a.bin\"\r\n\r\n" + long + "\r\n--x--\r\n"

	engines := map[string]func(*settingpb.Config) Engine{
		"std": Standard, "quic": Quic, "hertz": Hertz,
	}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			addr := serveEngine(t, engine(&settingpb.Config{}),
				inspectBodies(up.URL))

			got.Store(upstreamGotNone)
			assert.Equal(t, http.StatusRequestEntityTooLarge,
				postChunked(t, addr, "application/xml",
					"<a>"+long+"</a>"))
			assert.EqualValues(t, upstreamGotNone, got.Load())

			assert.Equal(t, http.StatusOK, postChunked(t, addr,
				"multipart/form-data; boundary=x", file))
			assert.EqualValues(t, len(file), got.Load())
		})
	}
}
