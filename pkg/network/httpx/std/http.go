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

package stdhttpx

import (
	"net/http"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

// Convert handler to an http.HandlerFunc; the forward headers of proxies
// name the client.
func Convert(handler szhttp.RequestHandler,
	proxies szhttp.TrustedProxies) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		StandardConverter(handler, resp, req, proxies)
	}
}

func StandardConverter(handler szhttp.RequestHandler,
	resp http.ResponseWriter, req *http.Request,
	proxies szhttp.TrustedProxies) {
	withBodyDeadline(resp, req, httpx.BodyReadTimeout)

	ctx := httpx.NewContext(req, resp, proxies)
	defer func() { _ = ctx.Close() }()

	if err := handler(ctx); err != nil {
		http.Error(resp, err.Error(), ctx.StatusCode())
	}
}
