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

package secure

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrulesets"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSecRulesetFraming the CRS sees how the body of an HTTP/1.1 request is
// sent, and one Host, as net/http reads it.
//
//nolint:funlen
func TestSecRulesetFraming(t *testing.T) {
	const (
		// a POST without Content-Length nor Transfer-Encoding
		noLength = 920180
		// a GET with a Transfer-Encoding
		bodyOfGet = 920171
	)
	tests := []struct {
		name       string
		giveMethod string
		giveHost   string
		want       int
		wantRule   int32
	}{
		{"chunked POST", "POST", "a.example.com", http.StatusCreated, 0},
		// 920350 alone is under the threshold
		{"chunked POST to an IP", "POST", "192.0.2.1",
			http.StatusCreated, 0},
		{"chunked GET", "GET", "a.example.com", http.StatusForbidden,
			bodyOfGet},
	}

	waf, err := secrulesets.Build(&secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs:    &secpb.Crs{Mode: secpb.EngineMode_ENGINE_MODE_ON},
	})
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(
				tt.giveMethod + " /api HTTP/1.1\r\nHost: " + tt.giveHost +
					"\r\nUser-Agent: Mozilla/5.0\r\nAccept: */*\r\n" +
					"Content-Type: application/x-www-form-urlencoded\r\n" +
					"Transfer-Encoding: chunked\r\n\r\n" +
					"4\r\nid=1\r\n0\r\n\r\n")))
			require.NoError(t, err)
			req.RemoteAddr = "198.51.100.7:4242"
			rec := httptest.NewRecorder()
			ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()
			log := &eventLog{}

			require.NoError(t, (&SecRuleset{log: log}).serve(ctx, waf,
				upstreamNext("", "ok")))

			assert.Equal(t, tt.want, rec.Code)
			assert.NotContains(t, log.rules, int32(noLength))
			if tt.wantRule != 0 {
				assert.Contains(t, log.rules, tt.wantRule)
			}
		})
	}
}
