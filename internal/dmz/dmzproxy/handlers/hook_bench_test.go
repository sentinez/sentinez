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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/defense/szscript"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

// BenchmarkHooksOneStage a namespace whose script hooks one stage, the
// request going through every stage scripts may hook.
func BenchmarkHooksOneStage(b *testing.B) {
	var h chains.Handler = chains.HandlerFunc(
		func(szhttp.Context) error { return nil })

	stages := szscript.Stages()
	for i := len(stages) - 1; i >= 0; i-- {
		h = wrapHooks(stages[i], h)
	}

	req := httptest.NewRequest(http.MethodGet, "http://"+_ns+"/api", nil)
	ctx := httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})
	ctx.SetScope(spaceOf(b, `
---@stage http.request/secrule
function noop(ctx) end`))
	b.ReportAllocs()

	for b.Loop() {
		_ = h.Handle(ctx)
	}
}
