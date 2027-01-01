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

package logging

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/pools/ingress"
	"github.com/stretchr/testify/assert"
)

// measuredContext answers the calls of setMeasures; the others panic.
type measuredContext struct {
	httpContext
	length string
	start  time.Time
}

func (c *measuredContext) Header(k []byte) []byte {
	if string(k) != "Content-Length" || c.length == "" {
		return nil
	}

	return []byte(c.length)
}

func (*measuredContext) ResponseSize() int64      { return 512 }
func (c *measuredContext) RequestTime() time.Time { return c.start }

func TestSetMeasures(t *testing.T) {
	tests := []struct {
		name      string
		giveLen   string
		wantBytes int64
	}{
		{name: "length", giveLen: "42", wantBytes: 42},
		{name: "none", wantBytes: 0},
		{name: "negative", giveLen: "-5", wantBytes: 0},
		{name: "invalid", giveLen: "x", wantBytes: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &measuredContext{
				length: tt.giveLen,
				start:  time.Now().Add(-time.Second),
			}
			event := ingress.Acquire()
			defer ingress.Release(event)

			setMeasures(ctx, event)

			assert.Equal(t, tt.wantBytes, event.RequestBytes)
			assert.Equal(t, int64(512), event.ResponseBytes)
			assert.GreaterOrEqual(t, event.DurationMicros,
				time.Second.Microseconds())
		})
	}
}

func TestNewEventTLSGroup(t *testing.T) {
	tests := []struct {
		name string
		give *tls.ConnectionState
		want string
	}{
		{"plain", nil, ""},
		{"hybrid", &tls.ConnectionState{CurveID: tls.X25519MLKEM768},
			"X25519MLKEM768"},
		{"classical", &tls.ConnectionState{CurveID: tls.X25519},
			"x25519"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.TLS = tt.give
			ctx := httpx.NewContext(req, httptest.NewRecorder(),
				szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()

			event := newEvent(ctx, ctx.RequestIP())
			defer ingress.Release(event)

			assert.Equal(t, tt.want, event.TlsGroup)
		})
	}
}

func TestSetResponseType(t *testing.T) {
	tests := []struct {
		name        string
		giveHeaders [][2]string
		want        string
	}{
		{name: "parameters", giveHeaders: [][2]string{
			{"X-A", "1"}, {"content-type", "text/html ; charset=utf-8"},
		}, want: "text/html"},
		{name: "bare", giveHeaders: [][2]string{
			{"Content-Type", "application/json"},
		}, want: "application/json"},
		{name: "none"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event := ingress.Acquire()
			defer ingress.Release(event)

			setResponseType(&fakeContext{headers: tt.giveHeaders}, event)

			assert.Equal(t, tt.want, event.ResponseContentType)
		})
	}
}

func TestSetHeaders(t *testing.T) {
	ctx := &fakeContext{headers: [][2]string{
		{"User-Agent", "ua"},
		{"Cookie", "a=b"},
		{"authorization", "Bearer secret"},
		{"Accept", "*/*"},
	}}
	event := ingress.Acquire()
	defer ingress.Release(event)

	setHeaders(ctx, event)

	assert.Equal(t, "User-Agent: ua\nAccept: */*\n", event.Headers)
}

func TestSetHeadersNone(t *testing.T) {
	event := ingress.Acquire()
	defer ingress.Release(event)

	setHeaders(&fakeContext{}, event)

	assert.Empty(t, event.Headers)
}
