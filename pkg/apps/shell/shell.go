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

// Package shell provides szshell: the shells of the console, a terminal in
// a sandbox on one edge. The API server books them over gRPC, and the
// browsers use them over a WebSocket.
package shell

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/sznet"
	"github.com/sentinez/common/sznet/consul"
	"github.com/sentinez/controlplane/pkg/passkey"
	"github.com/sentinez/core/szgrpc"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szhttp"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
	"github.com/sentinez/sentinez/pkg/apps/shell/session"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/sentinez/sentinez/pkg/network/wsz"
	"google.golang.org/grpc"
)

const (
	// Path the WebSocket is served at.
	Path = "/shell/ws"

	// _maxWaiting the most browsers that have not given their ticket yet.
	_maxWaiting = 64
)

var (
	errNeedsTLS = errors.New("off loopback it requires SZ_TLS_CA, " +
		"SZ_TLS_CERT and SZ_TLS_KEY")
	errNotWebSocket = errors.New("want ws(s)://host[:port]")
)

// Server is szshell.
type Server struct {
	conf    *settingpb.Config
	manager *session.Manager
	ws      *wsz.WebSocket
	grpc    *szgrpc.Server
	// address of the gRPC service
	address string
	// waiting a place per browser without a ticket yet
	waiting chan struct{}
}

// New returns the Server of conf; it fails on a config it could not serve.
func New(conf *settingpb.Config) (*Server, error) {
	registry, err := consul.New(conf.Get(settingpb.Sz_SZ_CONSUL_URI))
	if err != nil {
		return nil, err
	}

	runtime := sandbox.NewDocker(sandbox.Options{
		Image:     conf.Get(settingpb.Sz_SZ_SHELL_IMAGE),
		Runtime:   conf.Get(settingpb.Sz_SZ_SHELL_RUNTIME),
		Container: conf.Get(settingpb.Sz_SZ_SHELL_CONTAINER),
	})
	finder := nodes.New(registry, connection.TLSFromConfig(conf))

	return newServer(conf, finder, session.NewManager(runtime, finder))
}

func newServer(conf *settingpb.Config, finder Finder,
	manager *session.Manager) (*Server, error) {
	address, err := grpcAddress(conf)
	if err != nil {
		return nil, err
	}

	public, err := publicURL(conf)
	if err != nil {
		return nil, err
	}

	opts, err := serverOptions(conf)
	if err != nil {
		return nil, err
	}

	s := &Server{
		conf: conf, manager: manager, ws: wsz.NewServer(conf),
		grpc: szgrpc.New(opts...), address: address,
		waiting: make(chan struct{}, _maxWaiting),
	}
	shellpb.RegisterShellServiceServer(s.grpc.AsServer(),
		&service{finder: finder, manager: manager, url: public})

	origins := passkey.ClientOrigins(conf)
	if len(origins) == 0 {
		szlog.Warnf("no SZ_CLIENT_ORIGIN: browsers are refused")
	}

	return s, s.ws.HandlerFunc(Path, func(ctx szhttp.Context) error {
		return s.serve(ctx, origins)
	})
}

// grpcAddress the listen address of the gRPC service. Without TLS whoever
// reaches it opens shells: only a loopback IP is served then.
func grpcAddress(conf *settingpb.Config) (string, error) {
	key := settingpb.Sz_SZ_SHELL_GRPC_ADDRESS
	addr := conf.GetDefault(key, defaults.ShellGRPCAddress)

	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}

	if !sznet.IsLoopback(host) && !connection.TLSFromConfig(conf).Enabled() {
		return "", fmt.Errorf("%s: %s: %w", key, addr, errNeedsTLS)
	}

	return addr, nil
}

// serverOptions the internal mTLS of conf, for the API server alone; none
// without it.
func serverOptions(conf *settingpb.Config) ([]grpc.ServerOption, error) {
	tls := connection.TLSFromConfig(conf)
	if !tls.Enabled() {
		return nil, nil
	}

	opts, err := tls.ServerOptions()
	if err != nil {
		return nil, fmt.Errorf("shell: grpc tls: %w", err)
	}

	return append(opts, grpc.ChainUnaryInterceptor(authorizeAPI)), nil
}

// publicURL the URL of the WebSocket for the browsers.
func publicURL(conf *settingpb.Config) (string, error) {
	key := settingpb.Sz_SZ_SHELL_PUBLIC_URL

	u, err := url.Parse(strings.TrimRight(conf.Get(key), "/"))
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}

	if u.Scheme != "ws" && u.Scheme != "wss" || u.Host == "" ||
		u.Path != "" || u.RawQuery != "" {
		return "", fmt.Errorf("%s: %w", key, errNotWebSocket)
	}

	return u.String() + Path, nil
}

// Sweep removes the sandboxes left behind until ctx is done; it fails when
// no sandbox could start.
func (s *Server) Sweep(ctx context.Context) error {
	return s.manager.Run(ctx)
}

// ServeGRPC serves the API server until Shutdown.
func (s *Server) ServeGRPC() error {
	return s.grpc.Serve(s.conf, szgrpc.WithAddress(s.address))
}

// ServeWebSocket serves the browsers until Shutdown.
func (s *Server) ServeWebSocket() error {
	flag := s.conf.GetFlag()

	return s.ws.ListenAndServe(
		s.conf.GetDefault(settingpb.Sz_SZ_ADDRESS, defaults.ShellAddress),
		szhttp.WithCertificate(flag.GetCertFile(), flag.GetCertKeyFile()))
}

// Shutdown takes no new shell, then ends those open and removes their
// sandboxes.
func (s *Server) Shutdown(ctx context.Context) error {
	return errors.Join(s.manager.Shutdown(ctx), s.ws.Shutdown(ctx),
		s.grpc.Shutdown(ctx))
}

// serve runs the shell of the browser of ctx.
func (s *Server) serve(ctx szhttp.Context, origins []string) error {
	hc, ok := ctx.Unwrap().(*httpx.Context)
	if !ok {
		return szhttp.InternalServerError(ctx)
	}

	conn, err := hc.Upgrade(origins)
	if err != nil {
		return err
	}
	b := newBrowser(conn)

	shell, err := s.claim(b)
	if err != nil {
		szlog.Warnf("shell: browser refused: %v", err)
		b.Close(session.ErrTicket)

		return err
	}

	return shell.Run(b)
}

// claim returns the shell of the ticket b gives.
func (s *Server) claim(b *browser) (*session.Session, error) {
	select {
	case s.waiting <- struct{}{}:
		defer func() { <-s.waiting }()
	default:
		return nil, errors.New("too many browsers without a ticket")
	}

	ticket, err := b.ticket()
	if err != nil {
		return nil, err
	}

	return s.manager.Claim(ticket)
}
