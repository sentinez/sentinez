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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _immutable the Cache-Control StaticAssets sets.
var (
	_immutable = string(szbytestr.ValueCacheImmutable)
	_private   = string(szbytestr.ValueCachePrivate)
)

// origin a next writing a response of status with Cache-Control
// cacheControl ("" for none) through the writer of the context, as the
// reverse proxy does.
func origin(status int, cacheControl string) chains.Handler {
	return chains.HandlerFunc(func(ctx szhttp.Context) error {
		hctx, ok := ctx.Unwrap().(*httpx.Context)
		if !ok {
			return nil
		}

		w := hctx.Response()
		if cacheControl != "" {
			w.Header().Set(httpconst.HeaderCacheControl, cacheControl)
		}

		w.WriteHeader(status)
		_, err := w.Write([]byte("body"))

		return err
	})
}

func TestStaticAssetsCacheControl(t *testing.T) {
	tests := []struct {
		name       string
		givePath   string
		giveStatus int
		giveOrigin string
		want       string
	}{
		{"asset", "/app.js", http.StatusOK, "", _immutable},
		{"asset of any case", "/logo.PNG", http.StatusOK, "", _immutable},
		{"origin private", "/app.js", http.StatusOK, "private, no-store",
			"private, no-store"},
		{"origin max-age", "/app.css", http.StatusOK, "max-age=60",
			"max-age=60"},
		{"not found", "/app.js", http.StatusNotFound, "", ""},
		{"blocked", "/app.js", http.StatusForbidden, "", ""},
		{"bad gateway", "/app.js", http.StatusBadGateway, "", ""},
		{"not an asset", "/index.html", http.StatusOK, "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.givePath, nil)
			ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})

			err := (&StaticAssets{}).Handle(ctx,
				origin(tt.giveStatus, tt.giveOrigin))

			require.NoError(t, err)
			assert.Equal(t, tt.want,
				rec.Result().Header.Get(httpconst.HeaderCacheControl), "client")
			assert.Equal(t, tt.want, cacheControlOf(ctx), "caching stage")
		})
	}
}

// TestStaticAssetsCredentialed checks the asset of a request with
// credentials is kept by its browser only, unless the origin says
// otherwise.
func TestStaticAssetsCredentialed(t *testing.T) {
	tests := []struct {
		name       string
		giveHeader string
		giveOrigin string
		want       string
	}{
		{"cookie", httpconst.HeaderCookie, "", _private},
		{"authorization", httpconst.HeaderAuthorization, "", _private},
		{"other header", "Accept", "", _immutable},
		{"origin public", httpconst.HeaderCookie, "public", "public"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/account/x.css", nil)
			req.Header.Set(tt.giveHeader, "value")
			ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})

			require.NoError(t, (&StaticAssets{}).Handle(ctx,
				origin(http.StatusOK, tt.giveOrigin)))

			assert.Equal(t, tt.want, cacheControlOf(ctx))
		})
	}
}

func TestStaticAssetsHeldResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})
	// a stage after it holding the response, as the WAF does
	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		ctx.HoldResponse(func(int) szhttp.Hold { return szhttp.HoldBody })
		if err := origin(http.StatusOK, "").Handle(ctx); err != nil {
			return err
		}

		return ctx.ReleaseResponse()
	})

	require.NoError(t, (&StaticAssets{}).Handle(ctx, next))

	assert.Equal(t, _immutable,
		rec.Result().Header.Get(httpconst.HeaderCacheControl))
	assert.Equal(t, "body", rec.Body.String())
}

// cacheControlOf the Cache-Control of the response of ctx, as the caching
// stage reads it.
func cacheControlOf(ctx szhttp.Context) string {
	vs := ctx.ResponseHeader()[httpconst.HeaderCacheControl]
	if len(vs) == 0 {
		return ""
	}

	return string(vs[0])
}
