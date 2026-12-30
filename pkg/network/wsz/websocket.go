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

package wsz

import (
	"context"
	"fmt"
	"net/http"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

func NewServer(appConf *settingpb.Config) *WebSocket {
	return &WebSocket{
		routers: szsync.Map[string, func(szhttp.Context) error]{},
		meta:    appConf.GetMeta(),
		core: &http.Server{
			ReadHeaderTimeout: httpx.ReadHeaderTimeout,
			IdleTimeout:       httpx.IdleTimeout,
		},
	}
}

type WebSocket struct {
	routers szsync.Map[string, func(szhttp.Context) error]
	meta    *typepb.XMeta
	core    *http.Server
}

// HandlerFunc registers handler for path, it fails when path is taken.
func (ws *WebSocket) HandlerFunc(
	path string, handler func(szhttp.Context) error) error {
	if _, ok := ws.routers.Load(path); ok {
		return fmt.Errorf("websocket: handler already exists for path: %s",
			path)
	}

	ws.routers.Store(path, handler)

	return nil
}

// ListenAndServe serves the handlers at addr until Shutdown; it then
// returns http.ErrServerClosed.
func (ws *WebSocket) ListenAndServe(
	addr string, options ...szhttp.ServerOption) error {
	ws.core.Addr = addr
	ws.core.Handler = ws.mux()

	option := szhttp.NewOption(options...)
	if option.CertFile == "" || option.CertKeyFile == "" {
		return ws.core.ListenAndServe()
	}

	if option.TLSConfig != nil {
		szlog.Warnf("network: http ignore TLS config")
	}

	return ws.core.ListenAndServeTLS(option.CertFile, option.CertKeyFile)
}

// mux the registered handlers by path.
func (ws *WebSocket) mux() *http.ServeMux {
	mux := http.NewServeMux()

	ws.routers.Range(
		func(path string, handler func(szhttp.Context) error) bool {
			mux.HandleFunc(path, serve(handler))
			return true
		})

	return mux
}

func serve(handler szhttp.RequestHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
		defer func() { _ = ctx.Close() }()

		_ = handler(ctx)
	}
}

// Shutdown stops listening and waits for the requests in flight until ctx
// is done. The upgraded connections are not among them: they are closed by
// Manager.Shutdown.
func (ws *WebSocket) Shutdown(ctx context.Context) error {
	return ws.core.Shutdown(ctx)
}
