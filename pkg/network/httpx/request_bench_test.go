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
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
)

// _mapSink keeps the benchmarked maps alive.
var _mapSink map[string][][]byte

// benchBody a request body read again each iteration, allocating nothing.
type benchBody struct{ bytes.Reader }

func (*benchBody) Close() error { return nil }

// newBenchContext a context of newBenchRequest, closed with b.
func newBenchContext(b *testing.B, proxies szhttp.TrustedProxies) *Context {
	b.Helper()
	szlog.SetLogLevel(szlog.LevelInfo)

	ctx := NewContext(newBenchRequest(), httptest.NewRecorder(), proxies)
	b.Cleanup(func() { _ = ctx.Close() })

	return ctx
}

//nolint:funlen
func BenchmarkContextRequestIP(b *testing.B) {
	proxies, err := szhttp.ParseTrustedProxies("10.0.0.0/8, 192.168.0.0/16")
	if err != nil {
		b.Fatal(err)
	}

	benches := []struct {
		name    string
		proxies szhttp.TrustedProxies
		remote  string
		xff     string
	}{
		{name: "untrusted", remote: "203.0.113.7:5555"},
		{
			name: "trusted", proxies: proxies, remote: "10.0.0.2:5555",
			xff: "198.51.100.4, 192.168.1.1",
		},
		{
			name: "trusted spoofed chain", proxies: proxies,
			remote: "10.0.0.2:5555",
			xff:    "1.1.1.1, 2.2.2.2, 198.51.100.4, 192.168.1.1",
		},
	}

	for _, bb := range benches {
		b.Run(bb.name, func(b *testing.B) {
			ctx := newBenchContext(b, bb.proxies)
			ctx.req.RemoteAddr = bb.remote
			ctx.req.Header.Set("X-Forwarded-For", bb.xff)
			b.ReportAllocs()

			for b.Loop() {
				// the cache of the first call dropped: what a request pays
				ctx.ip = nil
				_sink = ctx.RequestIP()
			}
		})
	}
}

func BenchmarkContextHeader(b *testing.B) {
	benches := []struct {
		name string
		key  []byte
	}{
		{name: "canonical", key: []byte("User-Agent")},
		{name: "lower case", key: []byte("user-agent")},
		{name: "missing", key: []byte("X-Missing")},
	}

	for _, bb := range benches {
		b.Run(bb.name, func(b *testing.B) {
			ctx := newBenchContext(b, szhttp.TrustedProxies{})
			b.ReportAllocs()

			for b.Loop() {
				_sink = ctx.Header(bb.key)
			}
		})
	}
}

func BenchmarkContextHeaders(b *testing.B) {
	ctx := newBenchContext(b, szhttp.TrustedProxies{})
	b.ReportAllocs()

	for b.Loop() {
		_mapSink = ctx.Headers()
	}
}

func BenchmarkContextQueries(b *testing.B) {
	ctx := newBenchContext(b, szhttp.TrustedProxies{})
	ctx.req.URL.RawQuery = "a=1&b=2&c=3&tag=x&tag=y&q=select+1"

	b.Run("all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_mapSink = ctx.Queries()
		}
	})

	b.Run("one", func(b *testing.B) {
		k := []byte("q")
		b.ReportAllocs()
		for b.Loop() {
			_sink = ctx.Query(k)
		}
	})
}

// BenchmarkContextBody a request whose body the rules read, through the
// lifecycle of its context.
func BenchmarkContextBody(b *testing.B) {
	szlog.SetLogLevel(szlog.LevelInfo)

	for _, size := range []int{512, 16 << 10, 256 << 10} {
		b.Run(byteSize(size), func(b *testing.B) {
			payload := []byte(strings.Repeat("a", size))
			body := &benchBody{}
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			rec := httptest.NewRecorder()
			b.SetBytes(int64(size))
			b.ReportAllocs()

			for b.Loop() {
				body.Reset(payload)
				req.Body, req.ContentLength = body, int64(size)

				ctx := NewContext(req, rec, szhttp.TrustedProxies{})
				_sink = ctx.Body()
				// the upstream reads it whole
				_, _ = io.Copy(io.Discard, req.Body)
				_ = ctx.Close()
			}
		})
	}
}

func byteSize(n int) string {
	switch {
	case n >= 1<<20:
		return strconv.Itoa(n>>20) + "MiB"
	case n >= 1<<10:
		return strconv.Itoa(n>>10) + "KiB"
	}

	return strconv.Itoa(n) + "B"
}
