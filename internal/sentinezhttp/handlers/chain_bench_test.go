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
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// the namespaces of the chain benchmarks, one per setting
const (
	_benchPlain   = "plain.bench.example"
	_benchSecured = "secured.bench.example"
	_benchBlocked = "blocked.bench.example"

	// _benchKey the base64 secret key of the challenges
	_benchKey = "YmVuY2gtc2VjcmV0LWtleS1vZi0zMi1ieXRlcy1vayE="
)

// origin answers 200 in process, as an upstream with no latency: the
// benchmarks measure the edge, not the network.
type origin struct{}

func (origin) AcceptReverse(string, szhttp.ReverseOptions) (
	szhttp.ReverseProxy, error) {
	return origin{}, nil
}

func (origin) Serve(ctx szhttp.Context) {
	ctx.SetStatusCode(http.StatusOK)
}

func (origin) CloseIdleConnections() {}

// benchSetting a setting of ns proxying / to an upstream over http.
func benchSetting(ns string, security *edgepb.Security) *edgepb.Setting {
	return &edgepb.Setting{
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Domain: ns,
			Locations: []*edgepb.Location{{
				Location: "/",
				ProxyPass: []*edgepb.Upstream{{
					Server:   "origin.bench.example",
					Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
				}},
			}},
		}},
		Security: security,
	}
}

// secRule an active rule of expr taking action typ.
func secRule(id string, expr *rulepb.Expression,
	typ rulepb.SecurityActionType) *secrulepb.SecRule {
	return &secrulepb.SecRule{
		Id:     id,
		Status: typepb.Status_STATUS_ACTIVE,
		Expr:   expr,
		Action: &rulepb.SecurityAction{Type: typ},
	}
}

// pathIs an expression matching the requests of path.
func pathIs(path string) *rulepb.Expression {
	return &rulepb.Expression{OrCondition: []*rulepb.AndCondition{{
		Rules: []*rulepb.Rule{{Condition: &rulepb.Condition{
			Source:   rulepb.FieldSource_FIELD_SOURCE_PATH,
			Operator: rulepb.Operator_OPERATOR_EQ,
			Value:    structpb.NewStringValue(path),
		}}},
	}}}
}

// benchSettings the settings of the chain benchmarks: one without
// security, one whose limiter and rule let the request through, one
// whose rule blocks it.
func benchSettings() []*edgepb.Setting {
	all := &rulepb.Expression{OrCondition: []*rulepb.AndCondition{{}}}
	block := rulepb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK

	return []*edgepb.Setting{
		benchSetting(_benchPlain, nil),
		benchSetting(_benchSecured, &edgepb.Security{
			Secrules: []*edgepb.SecRule{{Ingress: secRule("srule_bench",
				pathIs("/never"), block)}},
			Limiters: []*edgepb.RateLimit{{
				Ingress:     secRule("srlim_bench", all, 0),
				TimeWindow:  "1s",
				Timeout:     "1s",
				MaxRequests: 1 << 62,
			}},
		}),
		benchSetting(_benchBlocked, &edgepb.Security{
			Secrules: []*edgepb.SecRule{{Ingress: secRule("srule_bench",
				all, block)}},
		}),
	}
}

// BenchmarkChain a request through the whole edge chain, as the server
// runs it: its context made, handled by every stage, then released.
// The records are not logged (szlog.LevelFatal), but in logged, a
// proxied request whose records are logged as in production
// (szlog.LevelInfo), their JSON lines dropped and exported nowhere:
// NewEvent and NewEgressEvent measure the records alone.
func BenchmarkChain(b *testing.B) {
	chain := newBenchChain(b, szlog.LevelFatal)
	logged := newBenchChain(b, szlog.LevelInfo)
	tests := []struct {
		name       string
		giveChain  *chains.Chain
		giveHost   string
		wantStatus int
	}{
		{"proxied", chain, _benchPlain, http.StatusOK},
		{"logged", logged, _benchPlain, http.StatusOK},
		{"secured", chain, _benchSecured, http.StatusOK},
		{"blocked", chain, _benchBlocked, http.StatusForbidden},
		{"unknown host", chain, "unknown.bench.example",
			http.StatusForbidden},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			benchChain(b, tt.giveChain, tt.giveHost, tt.wantStatus)
		})
	}
}

// BenchmarkChainParallel the requests of BenchmarkChain served by
// GOMAXPROCS goroutines at once, as the server serves its connections:
// ns/op is the wall time per request of them all, so 1e9 / ns/op the
// requests per second of the process. Each goroutine is a client of its
// own IP, but in same_ip, where all share one: the limiter then counts
// them on one key.
func BenchmarkChainParallel(b *testing.B) {
	chain := newBenchChain(b, szlog.LevelFatal)
	tests := []struct {
		name       string
		giveHost   string
		giveSameIP bool
	}{
		{"proxied", _benchPlain, false},
		{"secured", _benchSecured, false},
		{"secured same ip", _benchSecured, true},
		{"blocked", _benchBlocked, false},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			benchChainParallel(b, chain, tt.giveHost, tt.giveSameIP)
		})
	}
}

// newBenchChain the edge chain serving the settings of benchSettings,
// logging the records of level and above, their JSON lines dropped.
func newBenchChain(b *testing.B, level szlog.Level) *chains.Chain {
	b.Helper()

	mem := memory.NewLocal(origin{}.AcceptReverse, benchSettings()...)
	chain, err := New(mem, option.WithSecretKey(_benchKey),
		option.WithLevel(level), option.WithLogWriter(io.Discard))
	require.NoError(b, err)
	b.Cleanup(func() { _ = chain.Close() })

	return chain
}

// benchRequest a GET of host by a client of ip.
func benchRequest(host, ip string) *http.Request {
	req := httptest.NewRequest(http.MethodGet,
		"http://"+host+"/api/items?page=2", nil)
	req.Header.Set("User-Agent", "bench")
	req.RemoteAddr = ip + ":40000"

	return req
}

// benchChain a GET of host through chain, which answers it wantStatus.
func benchChain(b *testing.B, chain *chains.Chain, host string,
	wantStatus int) {
	b.Helper()

	req := benchRequest(host, "192.0.2.1")
	ctx := httpx.NewContext(req, httpxtest.NewDiscard(),
		szhttp.TrustedProxies{})
	require.NoError(b, chain.Handle(ctx))
	require.Equal(b, wantStatus, ctx.StatusCode())
	require.NoError(b, ctx.Close())

	httpxtest.Bench(b, req, func(ctx szhttp.Context) {
		_ = chain.Handle(ctx)
	})
}

// benchChainParallel GETs of host through chain from every goroutine,
// each with its request and writer; a client IP of its own unless
// sameIP.
func benchChainParallel(b *testing.B, chain *chains.Chain, host string,
	sameIP bool) {
	b.Helper()

	var clients atomic.Uint32
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		ip := "192.0.2.1"
		if n := clients.Add(1); !sameIP {
			ip = "10.0." + strconv.Itoa(int(n>>8&0xff)) + "." +
				strconv.Itoa(int(n&0xff))
		}

		req, w := benchRequest(host, ip), httpxtest.NewDiscard()
		for pb.Next() {
			w.Reset()
			ctx := httpx.NewContext(req, w, szhttp.TrustedProxies{})
			_ = chain.Handle(ctx)
			_ = ctx.Close()
		}
	})
}
