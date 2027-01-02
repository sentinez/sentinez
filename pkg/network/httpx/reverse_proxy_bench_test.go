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

package httpx_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/stretchr/testify/require"
)

// cannedTransport answers every request with a body of its size, as an
// upstream with no network.
type cannedTransport int64

func (c cannedTransport) RoundTrip(
	req *http.Request) (*http.Response, error) {

	return &http.Response{
		StatusCode:    http.StatusOK,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{},
		ContentLength: int64(c),
		Body: io.NopCloser(io.LimitReader(
			zeroReader{}, int64(c))),
		Request: req,
	}, nil
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { return len(p), nil }

// BenchmarkReverseProxy a request proxied to an upstream answering 1 KiB.
func BenchmarkReverseProxy(b *testing.B) {
	szlog.SetLogLevel(szlog.LevelInfo)

	proxy, err := httpx.NewReverseProxy("http://origin.bench.example",
		cannedTransport(1<<10))
	require.NoError(b, err)

	req := httptest.NewRequest(http.MethodGet, "http://a.example/", nil)
	httpxtest.Bench(b, req, func(ctx szhttp.Context) {
		// req is the request of every iteration, not one that loops
		req.Header.Del(httpconst.HeaderCDNLoop)
		proxy.Serve(ctx)

		if code := ctx.StatusCode(); code != http.StatusOK {
			b.Fatalf("status %d", code)
		}
	})
}
