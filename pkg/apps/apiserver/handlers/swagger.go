// Copyright 2025 Duc-Hung Ho.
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
	"strings"

	"github.com/sentinez/sentinez/api"
)

const _swaggerPath = "/swagger/"

// RegisterSwaggerRoutes serves the OpenAPI JSON under /api/ and the
// Swagger UI under /swagger/, where / and /swagger redirect.
func RegisterSwaggerRoutes(mux *http.ServeMux) {
	apifs := http.FileServer(http.FS(api.DocsV1()))
	mux.Handle("/api/", http.StripPrefix("/api/", apifs))

	swaggerfs := http.FileServer(http.FS(api.Swagger()))
	mux.Handle(_swaggerPath, swaggerHandler(swaggerfs))

	toSwagger := http.RedirectHandler(_swaggerPath,
		http.StatusMovedPermanently)
	mux.Handle("/swagger", toSwagger)
	// only /, the grpc-gateway keeps the rest of the "/" pattern
	mux.Handle("/{$}", toSwagger)
}

// swaggerHandler serves the Swagger UI, and redirects its requests of an
// OpenAPI JSON to /api/.
func swaggerHandler(swaggerfs http.Handler) http.Handler {
	ui := http.StripPrefix(_swaggerPath, swaggerfs)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".json") {
			target := "/api" + strings.TrimPrefix(r.URL.Path, "/swagger")
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			return
		}

		ui.ServeHTTP(w, r)
	})
}
