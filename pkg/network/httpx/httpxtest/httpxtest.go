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

// Package httpxtest helps the tests and benchmarks of the chain stages
// running on httpx contexts.
package httpxtest

import (
	"net/http"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

// Discard is a response writer dropping what it is given, counting its
// bytes: a recorder kept across the iterations of a benchmark grows its
// body, counted as theirs.
type Discard struct {
	h http.Header
	// N the bytes written since the last Reset
	N int
}

var _ http.ResponseWriter = (*Discard)(nil)

// NewDiscard returns a Discard with an empty header.
func NewDiscard() *Discard {
	return &Discard{h: http.Header{}}
}

func (d *Discard) Header() http.Header { return d.h }

func (*Discard) WriteHeader(int) {}

func (d *Discard) Write(b []byte) (int, error) {
	d.N += len(b)
	return len(b), nil
}

// Reset clears the header and the count written so far.
func (d *Discard) Reset() {
	clear(d.h)
	d.N = 0
}

// Bench runs handle on a context of req of its own each iteration, made
// and closed as the server does, answered into a Discard: a stage
// answering the request finds a new one each time. The context lifecycle
// is counted too (see httpx BenchmarkContextLifecycle).
func Bench(b *testing.B, req *http.Request, handle func(szhttp.Context)) {
	b.Helper()

	w := NewDiscard()
	b.ReportAllocs()

	for b.Loop() {
		Serve(w, req, handle)
	}
}

// Serve runs handle on a new context of req answered into w, emptied
// first, then closes it.
func Serve(w *Discard, req *http.Request, handle func(szhttp.Context)) {
	w.Reset()
	ctx := httpx.NewContext(req, w, szhttp.TrustedProxies{})
	handle(ctx)
	_ = ctx.Close()
}
