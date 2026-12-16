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

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szsync"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/cdnrules"
	"github.com/sentinez/sentinez/pkg/challenge"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCacheSkipsSystemPaths runs a Cache without a rule store: reaching
// the store or the cache would panic, so passing means both were skipped.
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

func TestMatchAny(t *testing.T) {
	yes := cdnrules.Entry{
		Eval: func(szhttp.Request, *secpb.MatchedRules) bool { return true },
	}
	no := cdnrules.Entry{
		Eval: func(szhttp.Request, *secpb.MatchedRules) bool { return false },
	}

	tests := []struct {
		name      string
		giveChain []cdnrules.Entry
		want      bool
	}{
		{"no rules", nil, false},
		{"none match", []cdnrules.Entry{no, no}, false},
		{"a later rule matches", []cdnrules.Entry{no, yes}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			ctx := httpx.NewContext(req, httptest.NewRecorder(),
				szhttp.TrustedProxies{})

			assert.Equal(t, tt.want, matchAny(ctx, tt.giveChain))
		})
	}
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
// back to back, would be the same key.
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Caching{buf: szsync.NewPool[bytes.Buffer]()}
			a := c.makeKey(keyContext(tt.giveA, tt.giveAEnc)).String()
			b := c.makeKey(keyContext(tt.giveB, tt.giveBEnc)).String()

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

// TestCacheSkipsUnsafeMethods checks a POST reaches the upstream every
// time, the first response not being replayed to the second.
func TestCacheSkipsUnsafeMethods(t *testing.T) {
	c, w := newBenchCache(), httpxtest.NewDiscard()
	req := httptest.NewRequest(http.MethodPost,
		"https://"+_benchNamespace+"/form", nil)
	ctx := httpx.NewContext(req, w, szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = _benchNamespace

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
