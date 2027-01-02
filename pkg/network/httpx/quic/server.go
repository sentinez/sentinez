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

package quichttpx

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"slices"
	"sync"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
)

var (
	_ szhttp.Server       = (*Server)(nil)
	_ szhttp.ReverseMaker = AcceptReverse
)

var errNoCertificate = errors.New("quic: tls certificate required")

func NewServer(appConf *settingpb.Config) szhttp.Server {
	return szhttp.DecoreServer(appConf, newServer())
}

func newServer() *Server {
	h3 := &http3.Server{
		IdleTimeout:    httpx.IdleTimeout,
		MaxHeaderBytes: _maxHeaderBytes,
	}

	return &Server{
		h3:      h3,
		h3Conns: newH3Conns(h3, httpx.ReadHeaderTimeout),
		tcp: &http.Server{
			IdleTimeout:       httpx.IdleTimeout,
			ReadHeaderTimeout: httpx.ReadHeaderTimeout,
			HTTP2:             httpx.HTTP2Config(),
		},
		mux:     http.NewServeMux(),
		drained: make(chan struct{}),
	}
}

// Server serves HTTP/3 over UDP and, on the same address, HTTP/1.1 and
// HTTP/2 over TCP. Clients always reach TCP first and only switch to HTTP/3
// after seeing the Alt-Svc header, so both listeners must be served.
type Server struct {
	mdw []func(szhttp.RequestHandler) szhttp.RequestHandler
	fn  szhttp.RequestHandler
	h3  *http3.Server
	// h3Conns serves the connections of h3.
	h3Conns *h3Conns

	tcp *http.Server
	mux *http.ServeMux
	opt szhttp.Option

	// drained is closed once Shutdown is over.
	drained   chan struct{}
	drainOnce sync.Once
}

// AcceptReverse is a [szhttp.ReverseMaker].
func AcceptReverse(target string,
	opts szhttp.ReverseOptions) (szhttp.ReverseProxy, error) {
	// Dialing HTTP/3 blindly hangs on TCP-only upstreams, so start on TCP
	// and switch only once the upstream advertises h3 via Alt-Svc.
	return httpx.NewReverseProxy(target, network.NewAltSvcTransport(opts))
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

	tlsConf, err := s.tlsConfig()
	if err != nil {
		return err
	}

	s.mux.Handle("/", stdhttpx.Convert(chain(s.fn, s.mdw...),
		s.opt.TrustedProxies))
	s.h3.Addr, s.h3.Handler = addr, s.mux
	s.h3.TLSConfig = tlsConf
	s.h3.ConnContext = s.opt.OnQuicConnect

	s.tcp.Addr, s.tcp.Handler = addr, http.HandlerFunc(s.serveTCP)
	// http.Server mutates NextProtos, keep it off the shared config.
	s.tcp.TLSConfig = tlsConf.Clone()
	s.tcp.ConnContext = s.opt.OnStdConnect

	return s.listenAndServe(addr, tlsConf)
}

// Shutdown stops both servers at once, letting the requests in flight
// finish until ctx is done; the ones left are then cut.
func (s *Server) Shutdown(ctx context.Context) error {
	defer s.drainOnce.Do(func() { close(s.drained) })

	var h3Err error
	var wg sync.WaitGroup
	wg.Go(func() {
		// h3 only accepts: it has no connection to wait for
		h3Err = errors.Join(s.h3.Shutdown(ctx), s.h3Conns.shutdown(ctx))
	})

	err := s.tcp.Shutdown(ctx)
	if err != nil {
		err = errors.Join(err, s.tcp.Close())
	}
	wg.Wait()

	return errors.Join(h3Err, err)
}

func (s *Server) listenAndServe(addr string, tlsConf *tls.Config) error {
	if s.opt.QuicListener == nil {
		l, err := network.QuicListen(addr, network.WithTLSConfig(tlsConf))
		if err != nil {
			return err
		}
		defer func() { _ = l.Close() }()

		s.opt.QuicListener = l
	}

	if s.opt.StdListener == nil {
		l, err := network.StdListen(addr, network.WithTCP())
		if err != nil {
			return err
		}
		defer func() { _ = l.Close() }()

		s.opt.StdListener = l
	}

	return s.serve(s.opt.QuicListener, s.opt.StdListener)
}

// serve runs both servers. When either fails, the other is closed. Both
// return as soon as Shutdown starts: it then waits for the end of Shutdown,
// since the caller closes the listeners, and with the QUIC one the
// connections still serving a request.
func (s *Server) serve(qln http3.QUICListener, sln net.Listener) error {
	errs := make(chan error, 2)
	go func() {
		errs <- s.h3.ServeListener(h3Listener{qln, s.h3Conns})
	}()
	go func() { errs <- s.tcp.ServeTLS(sln, "", "") }()

	err := <-errs
	if errors.Is(err, http.ErrServerClosed) {
		<-s.drained
	} else {
		err = errors.Join(err, s.h3.Close(), s.tcp.Close())
		s.h3Conns.close()
	}
	<-errs

	return err
}

// serveTCP advertises HTTP/3 so clients upgrade on their next request.
func (s *Server) serveTCP(w http.ResponseWriter, r *http.Request) {
	_ = s.h3.SetQUICHeaders(w.Header())
	s.mux.ServeHTTP(w, r)
}

// tlsConfig returns the TLS config with the certificate loaded. QUIC has no
// plaintext mode, and the QUIC listener clones the config on creation, so
// the certificate must be present before any listener is created.
func (s *Server) tlsConfig() (*tls.Config, error) {
	conf := s.opt.TLSConfig
	if conf == nil {
		conf = &tls.Config{MinVersion: tls.VersionTLS13}
	}

	if s.opt.CertFile != "" && s.opt.CertKeyFile != "" {
		cert, err := tls.LoadX509KeyPair(s.opt.CertFile, s.opt.CertKeyFile)
		if err != nil {
			return nil, err
		}

		conf.Certificates = []tls.Certificate{cert}
	}

	if len(conf.Certificates) == 0 && conf.GetCertificate == nil {
		return nil, errNoCertificate
	}

	return conf, nil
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
