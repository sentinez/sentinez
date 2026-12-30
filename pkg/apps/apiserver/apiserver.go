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

// Package apiserver provides the apiserver
package apiserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szlog/sdklog"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
)

// New returns the apiserver of conf, serving the control plane handlers
// of the process, which the cron jobs call too.
func New(conf *settingpb.Config, server grpcgateway.Server,
	handlers *controlplane.Handlers) *Server {
	srv := &Server{
		server:   server,
		conf:     conf,
		handlers: handlers,
	}

	return srv
}

// Server represents the sentinez app The apiserver application is the main
// entry point for the sentinez. It will automatically connect to other
// services via gRPC. Run the application along with other services
// in the cmd/ directory. The application provides APIs for users through
// a single HTTP gateway following the REST API standard. The application
// uses gRPC to connect to other services. Additionally, the system provides
// a Swagger UI interface for users to easily interact with the system
// through a web interface.
type Server struct {
	// server is the core server, manage http.ServeMux,
	// runtime.ServeMux and HTTP server
	server grpcgateway.Server
	conf   *settingpb.Config
	// auditExporter takes the audit log to Kafka or OTLP, nil without one.
	auditExporter *sdklog.Exporter
	// notifications serves the notification streams, nil until
	// initialized; closing it ends them.
	notifications *grpcgateway.LocalConn
	handlers      *controlplane.Handlers
}

// visitToEndpoint all service to external grpc server
func (srv *Server) VisitToEndpoint(ctx context.Context,
	conf *settingpb.Config,
	services ...grpcgateway.ServiceRegistrar) error {

	for _, service := range services {
		err := service.AcceptFromEndpoint(ctx, srv.server, conf)
		if err != nil {
			return err
		}
	}

	return nil
	// return errors.F("apiserver: failed to visit service")
}

// Visit all service to internal grpc handler
func (srv *Server) Visit(ctx context.Context,
	services ...grpcgateway.ServiceRegistrar) error {

	for _, service := range services {
		if err := service.Accept(ctx, srv.server); err != nil {
			return err
		}
	}

	return nil
	// return errors.F("apiserver: failed to visit service")
}

// Start the apiserver/gateway app
func (srv *Server) Start(ctx context.Context) error {
	if err := srv.Initialize(ctx, srv.conf); err != nil {
		return fmt.Errorf("apiserver: initialize: %w", err)
	}

	// Listen HTTP server (and apiserver calls to gRPC server endpoint);
	// with a certificate it serves HTTPS and HTTP/3.
	flag := srv.conf.GetFlag()
	return srv.server.ListenAndServe(
		srv.conf.GetDefault(
			settingpb.Sz_SZ_ADDRESS, defaults.APIServerAddress),
		szhttp.WithCertificate(flag.GetCertFile(), flag.GetCertKeyFile()),
	)
	// for DEBUG:
	// return fmt.Errorf("apiserver: failed to listen and serve")
}

func (srv *Server) Shutdown(ctx context.Context) error {
	szlog.Debug("apiserver: shutdown")

	// the streams first: an open stream keeps its HTTP connection busy,
	// which the HTTP shutdown waits for.
	return errors.Join(srv.notifications.Close(),
		srv.auditExporter.Shutdown(ctx),
		srv.server.Shutdown(ctx),
	)
}
