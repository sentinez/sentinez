// Copyright 2026 Sentinéz Labs.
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

package logging

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/pools/egress"
	"github.com/sentinez/sentinez/pkg/pools/ingress"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _maxEventBytes what an event may weigh, whatever the client sends: far
// from the 1 MB Kafka refuses.
const _maxEventBytes = 100 << 10

// hugeRequest a request of about 1 MB, in what give names.
func hugeRequest(give string) *http.Request {
	huge := strings.Repeat("a", 1<<20)
	req := httptest.NewRequest(http.MethodGet, "http://a.example.com/", nil)

	switch give {
	case "path":
		req.URL.Path += huge
	case "query":
		req.URL.RawQuery = "q=" + huge
	case "host":
		req.Host = huge
	case "method":
		req.Method = huge
	case "header name":
		req.Header.Set("X-"+huge, "1")
	case "many headers":
		for i := range 256 {
			req.Header.Set("X-"+strings.Repeat("a", i+1), huge[:4<<10])
		}
	default:
		req.Header.Set(give, huge)
	}

	return req
}

// TestEventsBounded no part of a request makes its events too large for
// Kafka: they would be missing from the analytics.
func TestEventsBounded(t *testing.T) {
	for _, give := range []string{
		"path", "query", "host", "method", "header name", "many headers",
		"X-Pad", "User-Agent", "Content-Type",
	} {
		t.Run(give, func(t *testing.T) {
			ctx := httpx.NewContext(hugeRequest(give),
				httptest.NewRecorder(), szhttp.TrustedProxies{})
			econtext.SetUpstreamHeader(ctx, "X-Copy",
				string(ctx.Header([]byte("X-Pad"))))

			in := newEvent(ctx, ctx.RequestIP())
			defer ingress.Release(in)
			out := newEgressEvent(ctx, econtext.Extra(ctx))
			defer egress.Release(out)

			assert.Less(t, in.SizeVT(), _maxEventBytes)
			assert.Less(t, out.SizeVT(), _maxEventBytes)
			assert.Contains(t, in.String(), econtext.CutMark)
		})
	}
}

func TestHeaderLines(t *testing.T) {
	long := strings.Repeat("v", econtext.MaxValueBytes)
	name := strings.Repeat("N", _maxHeadersBytes)
	tests := []struct {
		name string
		give [][2]string
		want string
	}{
		{"whole", [][2]string{{"A", long}, {"Cookie", "c"}},
			"A: " + long + "\n"},
		{"long value cut, the next kept",
			[][2]string{{"A", long + "12345"}, {"B", "b"}},
			"A: " + long + "\nB: b\n[truncated]: 5 bytes\n"},
		{"line that does not fit, the next kept",
			[][2]string{{name, ""}, {"B", "b"}},
			"B: b\n[truncated]: 32771 bytes\n"},
		{"long credential not told",
			[][2]string{{"Cookie", long + long}, {"B", "b"}}, "B: b\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lines headerLines
			for _, h := range tt.give {
				lines.add([]byte(h[0]), []byte(h[1]))
			}

			require.Equal(t, tt.want, string(lines.bytes()))
		})
	}
}

func TestSetHeadersOf_Bounded(t *testing.T) {
	x := &edgepb.ContextExtra{SetHeaders: map[string]string{
		"X-Forwarded-For": strings.Repeat("1", 1<<20),
	}}

	assert.Less(t, len(setHeadersOf(x)), _maxHeadersBytes+64)
}
