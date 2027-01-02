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

package dmzproxy

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
)

// TestEnginesGiveTheRequestURI $request_uri is the URI of the request, not
// the one the route rewrote, on every engine.
func TestEnginesGiveTheRequestURI(t *testing.T) {
	var got atomic.Value
	up := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			got.Store([2]string{r.RequestURI,
				r.Header.Get("X-Original-Path")})
		}))
	t.Cleanup(up.Close)

	st := blockAdmin(up.URL)
	loc := st.GetIngress().GetResource().GetLocations()[0]
	loc.Location, loc.ProxyRewrite = "/api", "/"
	loc.ProxySetHeaders = map[string]string{
		"X-Original-Path": "$request_uri",
	}

	engines := map[string]func(*settingpb.Config) Engine{
		"std": Standard, "quic": Quic, "hertz": Hertz,
	}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			addr := serveEngine(t, engine(&settingpb.Config{}), st)

			assert.Equal(t, http.StatusOK,
				getRaw(t, addr, "/api/uri?a=1"))
			assert.Equal(t, [2]string{"/uri?a=1", "/api/uri?a=1"},
				got.Load())
		})
	}
}
