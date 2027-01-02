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

package econtext_test

import (
	"testing"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/stretchr/testify/assert"
)

// httpContext names the embedded Context of fakeContext, whose Context
// method a field named Context would hide.
type httpContext = szhttp.Context

// fakeContext records the request headers SetUpstreamHeader sets.
type fakeContext struct {
	httpContext
	x       any
	headers map[string]string
}

func (c *fakeContext) X() any { return c.x }

func (c *fakeContext) SetHeader(k, v []byte) {
	c.headers[string(k)] = string(v)
}

func newFakeContext(x any) *fakeContext {
	return &fakeContext{x: x, headers: map[string]string{}}
}

func TestExtra(t *testing.T) {
	x := &edgepb.ContextExtra{}

	assert.Same(t, x, econtext.Extra(newFakeContext(x)))
}

func TestExtraWithout(t *testing.T) {
	tests := []struct {
		name string
		give any
	}{
		{name: "nil", give: nil},
		{name: "nil extra", give: (*edgepb.ContextExtra)(nil)},
		{name: "other type", give: "x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Nil(t, econtext.Extra(newFakeContext(tt.give)))
		})
	}
}

func TestSetUpstreamHeader(t *testing.T) {
	x := &edgepb.ContextExtra{}
	ctx := newFakeContext(x)

	econtext.SetUpstreamHeader(ctx, "X-Real-IP", "1.2.3.4")
	econtext.SetUpstreamHeader(ctx, "X-Forwarded-Prefix", "/api")

	want := map[string]string{
		"X-Real-IP":          "1.2.3.4",
		"X-Forwarded-Prefix": "/api",
	}
	assert.Equal(t, want, ctx.headers)
	assert.Equal(t, want, x.GetSetHeaders())
}

// sharingContext a fakeContext keeping the values of a shared header.
type sharingContext struct {
	*fakeContext
	shared map[string][]string
}

func (c *sharingContext) SetSharedHeader(k string, values []string) {
	c.shared[k] = values
}

func TestSharedHeaderSetUpstream(t *testing.T) {
	const key = "X-Forwarded-Prefix"

	const name = "x-forwarded-prefix"

	h := econtext.NewSharedHeader(name, "/api")
	want := map[string]string{name: "/api"}

	t.Run("copied", func(t *testing.T) {
		x := &edgepb.ContextExtra{}
		ctx := newFakeContext(x)

		h.SetUpstream(ctx)

		assert.Equal(t, want, ctx.headers)
		assert.Equal(t, want, x.GetSetHeaders())
	})

	t.Run("shared", func(t *testing.T) {
		x := &edgepb.ContextExtra{}
		ctx := &sharingContext{newFakeContext(x), map[string][]string{}}

		h.SetUpstream(ctx)

		assert.Empty(t, ctx.headers)
		assert.Equal(t, map[string][]string{key: {"/api"}}, ctx.shared)
		assert.Equal(t, want, x.GetSetHeaders())
	})
}

func TestSetUpstreamHeaderLastWins(t *testing.T) {
	x := &edgepb.ContextExtra{}
	ctx := newFakeContext(x)

	econtext.SetUpstreamHeader(ctx, "X-Tier", "free")
	econtext.SetUpstreamHeader(ctx, "X-Tier", "gold")

	assert.Equal(t, map[string]string{"X-Tier": "gold"}, x.GetSetHeaders())
	assert.Equal(t, "gold", ctx.headers["X-Tier"])
}

// TestSetUpstreamHeaderKeepsCDNLoop the header an edge tells a loop by is no
// setting nor script's to change.
func TestSetUpstreamHeaderKeepsCDNLoop(t *testing.T) {
	x := &edgepb.ContextExtra{}
	ctx := &sharingContext{newFakeContext(x), map[string][]string{}}

	econtext.SetUpstreamHeader(ctx, "cdn-loop", "")
	econtext.NewSharedHeader("cdn-loop", "").SetUpstream(ctx)

	assert.Empty(t, ctx.headers)
	assert.Empty(t, ctx.shared)
	assert.Empty(t, x.GetSetHeaders())
}

func TestSetUpstreamHeaderWithoutExtra(t *testing.T) {
	ctx := newFakeContext(nil)

	econtext.SetUpstreamHeader(ctx, "X-Tier", "gold")

	assert.Equal(t, "gold", ctx.headers["X-Tier"])
}
