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

package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _servedHost = "served.example.com"

// logBuffer the JSON lines of the records, written by the server.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.Write(p)
}

// has reports whether a record of kind was logged.
func (l *logBuffer) has(kind typepb.LogType) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return strings.Contains(l.buf.String(), kind.String())
}

// cdnRequests the cache status, domain and path of the CDN rule events.
func (l *logBuffer) cdnRequests(t *testing.T) []string {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()

	var got []string
	for line := range strings.Lines(l.buf.String()) {
		if !strings.Contains(line, typepb.LogType_LOG_TYPE_CDNRULE.String()) {
			continue
		}

		var rec struct {
			Event struct {
				Status deliverypb.CacheStatus `json:"cache_status"`
				Domain string                 `json:"request_domain"`
				Path   string                 `json:"request_path"`
			} `json:"event"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &rec))
		got = append(got, strings.Join([]string{rec.Event.Status.String(),
			rec.Event.Domain, rec.Event.Path}, " "))
	}

	return got
}

// serveEdge serves the whole chain on the std engine before origin, a CDN
// rule caching what it may, with the setting change makes of it, and
// returns its URL and its records.
func serveEdge(t *testing.T, origin http.HandlerFunc,
	change ...func(*edgepb.Setting)) (string, *logBuffer) {
	t.Helper()

	chain, logs := newServedChain(t, stdhttpx.AcceptReverse, origin,
		change...)
	edge := httptest.NewServer(
		stdhttpx.Convert(chain.Handle, szhttp.TrustedProxies{}))
	t.Cleanup(edge.Close)

	return edge.URL, logs
}

// newServedChain the chain of serveEdge, its proxies to origin built by
// accept, closed once the servers started after it are, and its records.
func newServedChain(t *testing.T, accept szhttp.ReverseMaker,
	origin http.HandlerFunc, change ...func(*edgepb.Setting),
) (*chains.Chain, *logBuffer) {
	t.Helper()

	up := httptest.NewServer(origin)
	t.Cleanup(up.Close)

	st := benchSetting(_servedHost, nil)
	st.Ingress.Resource.Locations[0].ProxyPass[0].Server =
		strings.TrimPrefix(up.URL, "http://")
	st.Delivery = &edgepb.Delivery{Cdn: []*deliverypb.CDN{{
		Rule: &deliverypb.CDNRule{
			Id:     "cdn_all",
			Status: typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}}},
		},
	}}}

	for _, f := range change {
		f(st)
	}
	logs := &logBuffer{}
	chain, err := New(space.NewLocal(accept, st),
		option.WithSecretKey(_benchKey), option.WithLevel(szlog.LevelInfo),
		option.WithLogWriter(logs))
	require.NoError(t, err)

	t.Cleanup(func() { _ = chain.Close() })

	return chain, logs
}

// getEdge a GET of target on the edge at base, with cookie if set.
func getEdge(t *testing.T, base, target, cookie string) (
	*http.Response, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		base+target, nil)
	require.NoError(t, err)
	req.Host = _servedHost
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	return http.DefaultClient.Do(req)
}

// TestCacheKeepsRequestsApart checks the response to a first request is
// not served from the cache to a second one it is not for.
func TestCacheKeepsRequestsApart(t *testing.T) {
	tests := []struct {
		name       string
		giveFirst  string
		giveCookie string
		giveSecond string
		want       string
	}{
		{"page of a user under an asset path", "/account/x.css",
			"session=user", "/account/x.css", "/account/x.css "},
		{"escaped slash", "/a%2Fb", "", "/a/b", "/a/b "},
	}

	base, _ := serveEdge(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w,
			r.URL.EscapedPath()+" "+r.Header.Get("Cookie"))
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, err := getEdge(t, base, tt.giveFirst, tt.giveCookie)
			require.NoError(t, err)
			_, _ = io.Copy(io.Discard, first.Body)
			require.NoError(t, first.Body.Close())

			second, err := getEdge(t, base, tt.giveSecond, "")
			require.NoError(t, err)
			body, err := io.ReadAll(second.Body)
			require.NoError(t, err)
			require.NoError(t, second.Body.Close())

			assert.Equal(t, tt.want, string(body))
		})
	}
}

// TestCDNEventsKeepTheRequest the event of a CDN rule has the domain and the
// path of the client, however the cache answered: the router rewrites the
// request before the event is logged.
func TestCDNEventsKeepTheRequest(t *testing.T) {
	base, logs := serveEdge(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/private" {
			w.Header().Set("Cache-Control", "no-store")
		}
		_, _ = io.WriteString(w, "ok")
	})

	for _, target := range []string{"/c2?a=1", "/c2?a=1", "/private"} {
		resp, err := getEdge(t, base, target, "")
		require.NoError(t, err)
		_, _ = io.Copy(io.Discard, resp.Body)
		require.NoError(t, resp.Body.Close())
	}

	var got []string
	require.Eventually(t, func() bool {
		got = logs.cdnRequests(t)
		return len(got) == 3
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, []string{
		"CACHE_STATUS_MISS served.example.com /c2?a=1",
		"CACHE_STATUS_HIT served.example.com /c2?a=1",
		"CACHE_STATUS_BYPASS served.example.com /private",
	}, got)
}

// TestCutResponseIsLogged checks the ingress, the egress and the CDN rule
// of a response cut short are logged, the reverse proxy panicking to abort
// it.
func TestCutResponseIsLogged(t *testing.T) {
	const size = 32 << 20

	tests := []struct {
		name string
		// giveSent the bytes the origin sends of the size it announces
		giveSent int
	}{
		{"by the client", size},
		{"by the origin", 1 << 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, logs := serveEdge(t,
				func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Length", strconv.Itoa(size))

					chunk := make([]byte, 64<<10)
					for range tt.giveSent / len(chunk) {
						_, _ = w.Write(chunk)
					}
				})

			resp, err := getEdge(t, base, "/big", "")
			require.NoError(t, err)
			_, _ = io.ReadFull(resp.Body, make([]byte, 64<<10))
			require.NoError(t, resp.Body.Close())

			assert.Eventually(t, func() bool {
				return logs.has(typepb.LogType_LOG_TYPE_HTTP_INGRESS) &&
					logs.has(typepb.LogType_LOG_TYPE_HTTP_EGRESS) &&
					logs.has(typepb.LogType_LOG_TYPE_CDNRULE)
			}, 5*time.Second, 10*time.Millisecond)
		})
	}
}
