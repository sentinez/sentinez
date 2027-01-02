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

package httphz

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReverseProxyStopsLoops an upstream that is the edge itself gets the
// request a few times, though the client names CDN-Loop in Connection.
//
//nolint:funlen
func TestReverseProxyStopsLoops(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		want   int
	}{
		{"request", http.Header{"Connection": {"cdn-loop"}},
			http.StatusLoopDetected},
		{"websocket", http.Header{
			"Connection":            {"Upgrade, cdn-loop"},
			"Upgrade":               {"websocket"},
			"Sec-Websocket-Version": {"13"},
			"Sec-Websocket-Key":     {"dGhlIHNhbXBsZSBub25jZQ=="},
		}, http.StatusLoopDetected},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var served atomic.Int32
			var proxy szhttp.ReverseProxy
			ready := make(chan struct{})
			addr := serveTLS(t, func(ctx szhttp.Context) error {
				<-ready
				// stops the test without the header
				if served.Add(1) > 50 {
					return szhttp.NotFound(ctx)
				}
				proxy.Serve(ctx)

				return nil
			})

			client := clientOf(t, "a.example.com", false)
			transport, ok := client.Transport.(*http.Transport)
			require.True(t, ok)
			var err error
			proxy, err = AcceptReverse("https://"+addr,
				szhttp.ReverseOptions{TLS: transport.TLSClientConfig})
			require.NoError(t, err)
			close(ready)

			req, err := http.NewRequestWithContext(t.Context(),
				http.MethodGet, "https://"+addr, nil)
			require.NoError(t, err)
			req.Header = tt.header
			resp, err := client.Do(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())

			assert.Equal(t, tt.want, resp.StatusCode)
			assert.Equal(t, int32(szhttp.MaxLoops+1), served.Load())
		})
	}
}
