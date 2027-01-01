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
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdnrules"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
)

const _benchNamespace = "bench.example.com"

// newBenchCache a Cache whose namespace has a rule matching every request.
func newBenchCache() *Caching {
	store := cdnrules.New()
	store.Store(_benchNamespace, &edgepb.Delivery{
		Cdn: []*deliveryrulepb.CDN{{Rule: &deliveryrulepb.CDNRule{
			Id:     "cdn_bench",
			Status: typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}},
			},
		}}},
	})

	return &Caching{
		store:  store,
		cached: cdncache.NewMemory(64 << 20),
		buf:    szsync.NewPool[bytes.Buffer](),
		log: szlog.NewLogCloser("bench", typepb.LogType_LOG_TYPE_CDNRULE,
			szlog.LevelError),
	}
}

// newBenchContext a request of the namespace, answered into w.
func newBenchContext(w http.ResponseWriter) szhttp.Context {
	req := httptest.NewRequest(http.MethodGet,
		"https://"+_benchNamespace+"/app.js?v=1", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	ctx := httpx.NewContext(req, w, szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = _benchNamespace

	return ctx
}

// upstream answers with status, a body of 16 KiB and 6 headers.
func upstream(status int) chains.Handler {
	body := bytes.Repeat([]byte("x"), 16<<10)

	return chains.HandlerFunc(func(ctx szhttp.Context) error {
		for _, k := range [...]string{
			"Content-Type", "Etag", "Last-Modified", "Date", "Age",
		} {
			ctx.SetResponseHeader([]byte(k), []byte("some value"))
		}

		ctx.SetResponseHeader([]byte("Vary"), []byte("Accept-Encoding"))

		ctx.SetStatusCode(status)
		ctx.SetBody(body)

		return nil
	})
}

func BenchmarkCacheHit(b *testing.B) {
	benchCache(b, http.StatusOK, true)
}

// BenchmarkCacheMissUncacheable a response the cache cannot keep, a 404:
// every request is a miss.
func BenchmarkCacheMissUncacheable(b *testing.B) {
	benchCache(b, http.StatusNotFound, false)
}

// benchCache serves b.N requests answered with status by the upstream,
// the first one filling the cache if warm.
func benchCache(b *testing.B, status int, warm bool) {
	szlog.SetLogLevel(szlog.LevelInfo)

	c, w := newBenchCache(), httpxtest.NewDiscard()
	ctx := newBenchContext(w)
	next := upstream(status)

	if warm {
		if err := c.Handle(ctx, next); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()

	for b.Loop() {
		w.Reset()
		ctx.ResetResponse()
		_ = c.Handle(ctx, next)
	}
}
