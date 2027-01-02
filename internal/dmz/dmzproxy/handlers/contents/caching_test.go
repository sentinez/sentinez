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

package contents

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/trafficrules"
	"github.com/sentinez/sentinez/pkg/challenge"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// TestCacheSkipsSystemPaths runs a Cache without a store: reaching it would
// panic, so passing means it was skipped.
func TestCacheSkipsSystemPaths(t *testing.T) {
	tests := []struct {
		name     string
		givePath string
	}{
		{"challenge", challenge.ChallengePath},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.givePath, nil)
			ctx := httpx.NewContext(req, httptest.NewRecorder(),
				szhttp.TrustedProxies{})
			ctx.SetScope(newBenchSpace())

			called := false
			next := chains.HandlerFunc(func(szhttp.Context) error {
				called = true
				return nil
			})

			require.NoError(t, (&Caching{}).Handle(ctx, next))
			assert.True(t, called)
		})
	}
}

func TestMatchFirst(t *testing.T) {
	yes := func(id string) cdnrules.Entry {
		return cdnrules.Entry{
			Eval: func(szhttp.Request, *secpb.MatchedRules) bool {
				return true
			},
			Rule: &deliveryrulepb.CDNRule{Id: id},
		}
	}
	no := cdnrules.Entry{
		Eval: func(szhttp.Request, *secpb.MatchedRules) bool { return false },
		Rule: &deliveryrulepb.CDNRule{Id: "no"},
	}

	tests := []struct {
		name      string
		giveChain []cdnrules.Entry
		want      string
	}{
		{"no rules", nil, ""},
		{"none match", []cdnrules.Entry{no, no}, ""},
		{"a later rule matches", []cdnrules.Entry{no, yes("b")}, "b"},
		{"the first match wins", []cdnrules.Entry{yes("a"), yes("b")}, "a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			ctx := httpx.NewContext(req, httptest.NewRecorder(),
				szhttp.TrustedProxies{})

			got := matchFirst(ctx, tt.giveChain)
			assert.Equal(t, tt.want, got.GetId())
		})
	}
}

// eventRecorder a szlog.EventExporter keeping a copy of each event.
type eventRecorder struct {
	got []*deliveryrulepb.CDNRuleEvent
}

func (r *eventRecorder) Export(
	_ typepb.LogType, _ szlog.Level, _ string, event proto.Message,
) {
	e, ok := proto.Clone(event).(*deliveryrulepb.CDNRuleEvent)
	if ok {
		r.got = append(r.got, e)
	}
}

// newRecordedCache a Cache as newBenchCache, and the events it logs.
func newRecordedCache() (*Caching, *eventRecorder) {
	c, events := newBenchCache(), &eventRecorder{}
	c.log = szlog.NewLogCloser("test", typepb.LogType_LOG_TYPE_CDNRULE,
		szlog.LevelInfo, szlog.WithEventExporter(events))

	return c, events
}

// TestHandleLogsTheCacheStatus checks the event of a request the rule
// matches: a miss the cache stores, then the hit it serves.
func TestHandleLogsTheCacheStatus(t *testing.T) {
	c, events := newRecordedCache()
	w := httpxtest.NewDiscard()
	ctx := newBenchContext(w)

	for range 2 {
		w.Reset()
		ctx.ResetResponse()
		require.NoError(t, c.Handle(ctx, upstream(http.StatusOK)))
	}

	require.Len(t, events.got, 2)
	assert.Equal(t, deliveryrulepb.CacheStatus_CACHE_STATUS_MISS,
		events.got[0].GetCacheStatus())
	assert.Equal(t, deliveryrulepb.CacheStatus_CACHE_STATUS_HIT,
		events.got[1].GetCacheStatus())

	hit := events.got[1]
	assert.Equal(t, "cdn_bench", hit.GetMatchedCdnruleId())
	assert.Equal(t, int32(http.StatusOK), hit.GetResponseStatus())
	assert.Equal(t, _benchNamespace, hit.GetRequestDomain())
	assert.NotEmpty(t, hit.GetId())
}

// TestHandleLogsBypass checks a response the cache cannot keep is
// logged as a bypass.
func TestHandleLogsBypass(t *testing.T) {
	c, events := newRecordedCache()
	w := httpxtest.NewDiscard()

	require.NoError(t, c.Handle(newBenchContext(w),
		upstream(http.StatusNotFound)))

	require.Len(t, events.got, 1)
	assert.Equal(t, deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS,
		events.got[0].GetCacheStatus())
	assert.Equal(t, int32(http.StatusNotFound),
		events.got[0].GetResponseStatus())
}

// TestHandleNoRuleLogsNothing checks a request of a namespace with no
// rule is not logged.
func TestHandleNoRuleLogsNothing(t *testing.T) {
	c, events := newRecordedCache()

	w := httpxtest.NewDiscard()
	ctx := newBenchContext(w)
	ctx.SetScope(&space.Space{})

	require.NoError(t, c.Handle(ctx, upstream(http.StatusOK)))

	assert.Empty(t, events.got)
}

// TestCacheHitServesStoredResponse checks the body and headers of a hit:
// the body is no longer cloned, so it must still be the stored one.
func TestCacheHitServesStoredResponse(t *testing.T) {
	c, w := newBenchCache(), httpxtest.NewDiscard()
	ctx := newBenchContext(w)
	next := upstream(http.StatusOK)
	require.NoError(t, c.Handle(ctx, next))

	w.Reset()
	ctx.ResetResponse()
	called := false
	require.NoError(t, c.Handle(ctx, chains.HandlerFunc(
		func(szhttp.Context) error { called = true; return nil })))

	assert.False(t, called)
	assert.Equal(t, "HIT", w.Header().Get("X-Cache"))
	assert.Equal(t, "some value", w.Header().Get("Etag"))
	assert.Equal(t, 16<<10, w.N)
}

// TestMakeKeySeparatesParts checks pairs of requests whose parts, written
// back to back or decoded, would be the same key.
func TestMakeKeySeparatesParts(t *testing.T) {
	tests := []struct {
		name     string
		giveA    string
		giveAEnc string
		giveB    string
		giveBEnc string
	}{
		{"path and query", "/a?b=1", "", "/ab=1", ""},
		{"query and encoding", "/p?x=1", "gzip", "/p?x=1gzip", ""},
		{"escaped slash", "/a%2Fb", "", "/a/b", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Caching{buf: szsync.NewPool[bytes.Buffer]()}
			s := &space.Space{}
			a := c.makeKey(keyContext(tt.giveA, tt.giveAEnc), s).String()
			b := c.makeKey(keyContext(tt.giveB, tt.giveBEnc), s).String()

			assert.NotEqual(t, a, b)
		})
	}
}

// keyContext a GET of target on example.com, with Accept-Encoding enc if
// set.
func keyContext(target, enc string) szhttp.Context {
	req := httptest.NewRequest(http.MethodGet,
		"https://example.com"+target, nil)
	if enc != "" {
		req.Header.Set("Accept-Encoding", enc)
	}

	return httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})
}

// TestCacheKeysTheTrafficRulesOfTheSpace checks a response is served to the
// requests its traffic rules make the same of: once a reload changes them, the
// requests of the new Space get their own.
func TestCacheKeysTheTrafficRulesOfTheSpace(t *testing.T) {
	c, w := newBenchCache(), httpxtest.NewDiscard()
	before, after := newBenchSpace(), newBenchSpace()
	after.TrafficRules = []trafficrules.Entry{{
		Eval: func(szhttp.Request, *secpb.MatchedRules) bool {
			return true
		},
		Key: []byte("route"),
	}}

	calls := 0
	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		calls++
		return upstream(http.StatusOK).Handle(ctx)
	})

	wantCalls := []int{1, 1, 2, 2, 2}
	for i, s := range []*space.Space{before, before, after, after, before} {
		w.Reset()
		ctx := newBenchContext(w)
		ctx.SetScope(s)
		require.NoError(t, c.Handle(ctx, next))
		assert.Equal(t, wantCalls[i], calls, "request %d", i)
	}
}

// TestCacheServesNoOtherScope checks a domain that moves to another tenant,
// resource or namespace is not served what the former one cached (#728).
func TestCacheServesNoOtherScope(t *testing.T) {
	c, events := newRecordedCache()
	w := httpxtest.NewDiscard()

	serve := func(scope string) deliveryrulepb.CacheStatus {
		s := newBenchSpace()
		s.CacheScope = []byte(scope)
		w.Reset()
		ctx := newBenchContext(w)
		ctx.SetScope(s)
		require.NoError(t, c.Handle(ctx, upstream(http.StatusOK)))

		return events.got[len(events.got)-1].GetCacheStatus()
	}

	const hit, miss = deliveryrulepb.CacheStatus_CACHE_STATUS_HIT,
		deliveryrulepb.CacheStatus_CACHE_STATUS_MISS

	assert.Equal(t, miss, serve("former"))
	assert.Equal(t, hit, serve("former"))
	assert.Equal(t, miss, serve("next"))
	assert.Equal(t, hit, serve("next"))
}

// TestCacheSkipsUnsafeMethods checks a POST reaches the upstream every
// time, the first response not being replayed to the second.
func TestCacheSkipsUnsafeMethods(t *testing.T) {
	c, w := newBenchCache(), httpxtest.NewDiscard()
	req := httptest.NewRequest(http.MethodPost,
		"https://"+_benchNamespace+"/form", nil)
	ctx := httpx.NewContext(req, w, szhttp.TrustedProxies{})
	ctx.SetScope(newBenchSpace())

	calls := 0
	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		calls++
		return upstream(http.StatusOK).Handle(ctx)
	})

	for range 2 {
		w.Reset()
		ctx.ResetResponse()
		require.NoError(t, c.Handle(ctx, next))
	}

	assert.Equal(t, 2, calls)
}
