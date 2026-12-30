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
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
)

// discardWriter a client that keeps nothing: a recorder would grow its
// body every iteration.
type discardWriter struct{ header http.Header }

func (w *discardWriter) Header() http.Header       { return w.header }
func (*discardWriter) WriteHeader(int)             {}
func (*discardWriter) Write(b []byte) (int, error) { return len(b), nil }

func newDiscardWriter() *discardWriter {
	return &discardWriter{header: http.Header{}}
}

// benchUpstream writes a response as the reverse proxy does: headers,
// status, then the body in chunks of 32 KiB, as io.CopyBuffer does.
func benchUpstream(w http.ResponseWriter, status int, body []byte) {
	h := w.Header()
	clear(h)
	h["Content-Type"] = []string{"text/html"}
	h["X-Upstream"] = []string{"1"}
	w.WriteHeader(status)

	for len(body) > 0 {
		n := min(len(body), 32<<10)
		_, _ = w.Write(body[:n])
		body = body[n:]
	}
}

// BenchmarkResponse a proxied response, through the lifecycle of its
// context, as each stage leaves it.
//
//nolint:funlen
func BenchmarkResponse(b *testing.B) {
	szlog.SetLogLevel(szlog.LevelInfo)

	benches := []struct {
		name string
		// stage what the stages do before the upstream answers
		stage func(ctx *Context)
		// after what they do once it did
		after func(ctx *Context)
	}{
		{name: "pass", stage: func(*Context) {}, after: func(*Context) {}},
		{
			name:  "capture",
			stage: (*Context).CaptureResponse,
			after: func(*Context) {},
		},
		{
			name: "hold head",
			stage: func(ctx *Context) {
				ctx.HoldResponse(func(int) szhttp.Hold {
					return szhttp.HoldRelease
				})
			},
			after: func(*Context) {},
		},
		{
			name: "hold body release",
			stage: func(ctx *Context) {
				ctx.HoldResponse(func(int) szhttp.Hold {
					return szhttp.HoldBody
				})
			},
			after: func(ctx *Context) { _ = ctx.ReleaseResponse() },
		},
		{
			name: "hold drop",
			stage: func(ctx *Context) {
				ctx.HoldResponse(func(int) szhttp.Hold {
					return szhttp.HoldDrop
				})
			},
			after: func(ctx *Context) {
				_ = ctx.DropResponse()
				_ = szhttp.String(ctx, http.StatusForbidden, []byte("blocked"))
			},
		},
	}

	for _, bb := range benches {
		for _, size := range []int{1 << 10, 64 << 10} {
			b.Run(bb.name+"/"+byteSize(size), func(b *testing.B) {
				body := []byte(strings.Repeat("a", size))
				req := newBenchRequest()
				w := newDiscardWriter()
				b.SetBytes(int64(size))
				b.ReportAllocs()

				for b.Loop() {
					clear(w.header)
					ctx := NewContext(req, w, szhttp.TrustedProxies{})
					bb.stage(ctx)
					benchUpstream(ctx.Response(), http.StatusOK, body)
					bb.after(ctx)
					_sink = ctx.ResponseBody()
					_ = ctx.Close()
				}
			})
		}
	}
}

func BenchmarkContextString(b *testing.B) {
	szlog.SetLogLevel(szlog.LevelInfo)

	req, w := newBenchRequest(), newDiscardWriter()
	msg := []byte("blocked by sentinez")
	b.ReportAllocs()

	for b.Loop() {
		ctx := NewContext(req, w, szhttp.TrustedProxies{})
		_ = szhttp.String(ctx, http.StatusForbidden, msg)
		_ = ctx.Close()
	}
}

func BenchmarkContextJSON(b *testing.B) {
	szlog.SetLogLevel(szlog.LevelInfo)

	req, w := newBenchRequest(), newDiscardWriter()
	msg := []byte(`{"error":"blocked","request_id":"req_01J"}`)
	b.ReportAllocs()

	for b.Loop() {
		ctx := NewContext(req, w, szhttp.TrustedProxies{})
		_ = szhttp.JSON(ctx, http.StatusForbidden, msg)
		_ = ctx.Close()
	}
}
