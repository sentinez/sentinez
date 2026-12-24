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

package httphz

import (
	"io"
	"net/http"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServerName the SNI is the one of the TLS conn, whatever carries the
// request on it.
func TestServerName(t *testing.T) {
	const sni, host = "a.example.com", "b.example.com"

	addr := serveTLS(t, func(ctx szhttp.Context) error {
		return szhttp.String(ctx, http.StatusOK,
			[]byte(ctx.ServerName()+" "+string(ctx.Host())))
	})

	tests := []struct {
		name      string
		giveH2    bool
		wantProto int
	}{
		{"http1", false, 1},
		{"http2", true, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(),
				http.MethodGet, "https://"+addr+"/", nil)
			require.NoError(t, err)
			req.Host = host

			resp, err := clientOf(t, sni, tt.giveH2).Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, tt.wantProto, resp.ProtoMajor)
			assert.Equal(t, sni+" "+host, string(body))
		})
	}
}
