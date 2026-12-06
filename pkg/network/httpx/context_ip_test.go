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

package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:funlen
func TestContextRequestIP(t *testing.T) {
	proxies, err := szhttp.ParseTrustedProxies("10.0.0.0/8")
	require.NoError(t, err)

	tests := []struct {
		name        string
		giveProxies szhttp.TrustedProxies
		giveRemote  string
		giveHeader  http.Header
		want        string
	}{
		{
			name:       "no trusted proxy, spoofed xff",
			giveRemote: "203.0.113.9:5555",
			giveHeader: http.Header{"X-Forwarded-For": {"1.1.1.1"}},
			want:       "203.0.113.9",
		},
		{
			name:        "untrusted peer, spoofed real ip",
			giveProxies: proxies,
			giveRemote:  "203.0.113.9:5555",
			giveHeader:  http.Header{"X-Real-Ip": {"1.1.1.1"}},
			want:        "203.0.113.9",
		},
		{
			name:        "trusted peer, right-most untrusted hop",
			giveProxies: proxies,
			giveRemote:  "10.0.0.2:5555",
			giveHeader: http.Header{"X-Forwarded-For": {
				"1.1.1.1", "198.51.100.4, 10.0.0.9"}},
			want: "198.51.100.4",
		},
		{
			name:        "trusted peer, real ip",
			giveProxies: proxies,
			giveRemote:  "10.0.0.2:5555",
			giveHeader:  http.Header{"X-Real-Ip": {"198.51.100.4"}},
			want:        "198.51.100.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.giveRemote
			req.Header = tt.giveHeader

			ctx := NewContext(req, httptest.NewRecorder(), tt.giveProxies)
			defer func() { _ = ctx.Close() }()

			assert.Equal(t, tt.want, string(ctx.RequestIP()))
			assert.Equal(t, tt.want, string(ctx.RequestIP()))
		})
	}
}
