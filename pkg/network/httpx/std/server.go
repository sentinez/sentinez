// Copyright 2025 Sentinéz Labs.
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
	"context"
	"net/http"
	"slices"

	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

var (
	_ szhttp.Server       = (*Server)(nil)
	_ szhttp.ReverseMaker = AcceptReverse
)

func NewServer(appConf *settingpb.Config) szhttp.Server {
	return szhttp.DecoreServer(appConf, &Server{
		core: newCore(),
		mux:  http.NewServeMux(),
	})
}

// newCore the http.Server of both schemes, with the timeouts of the edge
// (see httpx.ReadHeaderTimeout).
func newCore() *http.Server {
	return &http.Server{
		ReadHeaderTimeout: httpx.ReadHeaderTimeout,
		IdleTimeout:       httpx.IdleTimeout,
		HTTP2:             httpx.HTTP2Config(),
	}
}

type Server struct {
	mdw  []func(szhttp.RequestHandler) szhttp.RequestHandler
	fn   szhttp.RequestHandler
	core *http.Server
	mux  *http.ServeMux
	opt  szhttp.Option
}

// AcceptReverse is a [szhttp.ReverseMaker].
func AcceptReverse(target string,
	opts szhttp.ReverseOptions) (szhttp.ReverseProxy, error) {
	return httpx.NewReverseProxy(target, network.StandardTransporter(opts))
}

func (s *Server) Use(
	mdw ...func(next szhttp.RequestHandler) szhttp.RequestHandler) {
	s.mdw = append(s.mdw, mdw...)
}

// Handle implements [szhttp.Server]. fn is served, wrapped by the
// middleware of Use, once ListenAndServe has the options.
func (s *Server) Handle(fn szhttp.RequestHandler) {
	s.fn = fn
}

func (s *Server) ListenAndServe(
	addr string, opts ...szhttp.ServerOption) error {
	for _, opt := range opts {
		opt(&s.opt)
	}

	s.mux.Handle("/",
		Convert(chain(s.fn, s.mdw...), s.opt.TrustedProxies))
	s.core.Addr = addr
	s.core.Handler = s.mux

	s.onAcceptConn()

	if s.opt.HasCertificate() {
		s.core.TLSConfig = s.opt.TLSConfig

		return s.listenAndServeTLS(s.opt.CertFile, s.opt.CertKeyFile)
	}

	return s.listenAndServe()
}

func (s *Server) onAcceptConn() {
	if s.opt.OnStdConnect == nil {
		return
	}

	s.core.ConnContext = s.opt.OnStdConnect
}

func (s *Server) listenAndServe() error {
	if s.core.Addr == "" {
		s.core.Addr = ":http"
	}

	if s.opt.StdListener == nil {
		l, err := network.StdListen(s.core.Addr, network.WithTCP())
		if err != nil {
			return err
		}
		defer func() { _ = l.Close() }()

		s.opt.StdListener = l
	}

	return s.core.Serve(s.opt.StdListener)
}

func (s *Server) listenAndServeTLS(certFile, keyFile string) error {
	if s.core.Addr == "" {
		s.core.Addr = ":https"
	}

	if s.opt.StdListener == nil {
		l, err := network.StdListen(s.core.Addr, network.WithTCP())
		if err != nil {
			return err
		}
		defer func() { _ = l.Close() }()

		s.opt.StdListener = l
	}

	return s.core.ServeTLS(s.opt.StdListener, certFile, keyFile)
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.core.Shutdown(ctx)
}

func chain(
	h szhttp.RequestHandler,
	m ...func(szhttp.RequestHandler) szhttp.RequestHandler,
) szhttp.RequestHandler {
	for _, v := range slices.Backward(m) {
		h = v(h)
	}

	return h
}
