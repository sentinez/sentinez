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

package apiserverhdl

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// newSwaggerMux the swagger routes beside the "/" of the grpc-gateway,
// which answers 418.
func newSwaggerMux() *http.ServeMux {
	mux := http.NewServeMux()
	RegisterSwaggerRoutes(mux)
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter,
		_ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	return mux
}

func TestRegisterSwaggerRoutes(t *testing.T) {
	tests := []struct {
		name         string
		giveMethod   string
		givePath     string
		wantStatus   int
		wantLocation string
	}{
		{"root", http.MethodGet, "/", http.StatusMovedPermanently,
			_swaggerPath},
		{"root post", http.MethodPost, "/", http.StatusMovedPermanently,
			_swaggerPath},
		{"swagger", http.MethodGet, "/swagger", http.StatusMovedPermanently,
			_swaggerPath},
		{"spec", http.MethodGet, "/swagger/v1/a.json",
			http.StatusTemporaryRedirect, "/api/v1/a.json"},
		{"gateway", http.MethodGet, "/iam/users", http.StatusTeapot, ""},
	}

	mux := newSwaggerMux()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(tt.giveMethod, tt.givePath,
				http.NoBody))

			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantLocation, w.Header().Get("Location"))
		})
	}
}
