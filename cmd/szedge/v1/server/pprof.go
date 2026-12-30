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

package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szrunner"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

const _pprofHeaderTimeout = 10 * time.Second

// Pprof exposes runtime profiling data at SZ_PPROF_ADDRESS, off when it
// is unset. It has no auth and its dumps hold the memory of the edge
// (requests, headers, keys): keep it on loopback.
//
//	SZ_PPROF_ADDRESS=127.0.0.1:6060
//	go tool pprof http://127.0.0.1:6060/debug/pprof/profile
func Pprof(c *szrunner.Context[http.Server]) {
	c.Inject(newPprofServer)

	c.Serve(func(_ context.Context, server *http.Server) error {
		if server == nil {
			return nil
		}

		err := server.ListenAndServe()
		if !errors.Is(err, http.ErrServerClosed) {
			// Profiling is optional: the edge keeps serving without it.
			szlog.Warnf("pprof: %v", err)
		}

		return nil
	})

	c.OnStop(func(ctx context.Context, server *http.Server) error {
		if server == nil {
			return nil
		}

		return server.Shutdown(ctx)
	})
}

// newPprofServer the net/http/pprof server of SZ_PPROF_ADDRESS, nil
// (profiling off) when it is unset; an address off loopback is served,
// with a warning.
func newPprofServer(conf *settingpb.Config) (*http.Server, error) {
	key := settingpb.Sz_SZ_PPROF_ADDRESS

	addr := conf.Get(key)
	if addr == "" {
		return nil, nil
	}

	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}

	if !isLoopback(host) {
		szlog.Warnf("%s: %s is not loopback: whoever reaches it reads "+
			"the memory of the edge", key, addr)
	}

	return &http.Server{
		Addr:              addr,
		Handler:           pprofMux(),
		ReadHeaderTimeout: _pprofHeaderTimeout,
	}, nil
}

// isLoopback reports whether host, of a listen address, is a loopback
// one: localhost or a loopback IP. An empty host is every interface.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// pprofMux the handlers of net/http/pprof, on a mux of their own: the
// pprof server serves them only, not whatever else is on
// http.DefaultServeMux (where the import of net/http/pprof puts them too,
// which no other server of the edge serves).
func pprofMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	return mux
}
