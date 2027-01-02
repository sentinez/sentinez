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

package secure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/contrib/httphz"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrulesets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// postHertz sends a body through the CRS and the reverse proxy of the Hertz
// engine to the origin at url, and returns the status.
func postHertz(t *testing.T, url, contentType, body string) int {
	t.Helper()

	waf, err := secrulesets.Build(&secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs: &secpb.Crs{
			Mode:       secpb.EngineMode_ENGINE_MODE_ON,
			Categories: []secpb.Category{secpb.Category_CATEGORY_SQLI},
			Request:    &secpb.RequestPolicy{BodyAccess: true},
		},
	})
	require.NoError(t, err)
	proxy, err := httphz.AcceptReverse(url, szhttp.ReverseOptions{})
	require.NoError(t, err)

	rc := app.NewContext(0)
	rc.Request.SetRequestURI("/login")
	rc.Request.Header.SetMethod(http.MethodPost)
	rc.Request.SetBodyString(body)
	rc.Request.Header.SetContentLength(len(body))
	if contentType != _typeNone {
		rc.Request.Header.SetContentTypeBytes([]byte(contentType))
	}

	ctx := httphz.NewContext(context.Background(), rc,
		szhttp.TrustedProxies{})
	defer func() { _ = ctx.Close() }()

	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		proxy.Serve(ctx)
		return nil
	})
	require.NoError(t, (&SecRuleset{log: &eventLog{}}).
		serve(ctx, waf, next))

	return rc.Response.StatusCode()
}

// TestHertzBodyWithoutType a body without a type is inspected whole or
// refused, and the origin gets it without one.
func TestHertzBodyWithoutType(t *testing.T) {
	pad := strings.Repeat("a=1&", 1001)
	tests := []struct {
		name     string
		giveType string
		giveBody string
		want     int
	}{
		{"form, padded", _typeForm, pad + "id=" + _sqli, 400},
		{"no type", _typeNone, "id=" + _sqli, 403},
		{"no type, padded", _typeNone, pad + "id=" + _sqli, 400},
		{"no type, clean", _typeNone, "a=1", 204},
	}

	var types []string
	origin := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			types = append(types, r.Header.Values("Content-Type")...)
			w.WriteHeader(http.StatusNoContent)
		}))
	t.Cleanup(origin.Close)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				postHertz(t, origin.URL, tt.giveType, tt.giveBody))
			assert.Empty(t, types)
		})
	}
}
