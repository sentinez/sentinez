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

//go:build !race

package handlers

import (
	"net/http"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestChainAllocs keeps the allocations of a request through the chain
// from growing back: the one of a proxied request is its id, which its
// events keep. Not under the race detector, whose pools drop objects.
func TestChainAllocs(t *testing.T) {
	chain := newBenchChain(t, szlog.LevelFatal)
	tests := []struct {
		name       string
		giveHost   string
		wantStatus int
		wantMax    float64
	}{
		{"proxied", _benchPlain, http.StatusOK, 1},
		{"secured", _benchSecured, http.StatusOK, 1},
		{"blocked", _benchBlocked, http.StatusForbidden, 4},
		{"unknown host", "unknown.bench.example",
			http.StatusForbidden, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := benchRequest(tt.giveHost, "192.0.2.1")
			w := httpxtest.NewDiscard()
			status := 0

			allocs := testing.AllocsPerRun(1000, func() {
				httpxtest.Serve(w, req, func(ctx szhttp.Context) {
					_ = chain.Handle(ctx)
					status = ctx.StatusCode()
				})
			})

			require.Equal(t, tt.wantStatus, status)
			assert.LessOrEqual(t, allocs, tt.wantMax)
		})
	}
}
