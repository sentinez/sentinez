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

package apiserver

import (
	"context"

	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/controlplane/pkg/passkey"
	"github.com/sentinez/pkg/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	registrar "github.com/sentinez/sentinez/internal/apps/apiserver/controlplane/v1"
	"github.com/sentinez/sentinez/internal/apps/apiserver/handlers"
	"github.com/sentinez/sentinez/internal/apps/apiserver/middleware"
	"github.com/sentinez/sentinez/pkg/interceptor"
)

var _scope = []string{
	"/iam",
	"/tenant",
	"/greeter",
	"/analytic",
	"/communication",
}

func (srv *Server) Initialize(
	ctx context.Context, conf *settingpb.Config) error {

	srv.useMiddleware(conf)

	// register all custom handlers to the server
	handlers.RegisterSwaggerRoutes(srv.server.HTTPMux())

	srv.useNotifications()

	return srv.visitServices(ctx, conf)
}

// visitServices registers the services of the control plane, each with the
// audit log in front of its authorization.
func (srv *Server) visitServices(ctx context.Context,
	conf *settingpb.Config) error {
	audit, exporter, err := auditInterceptor(conf)
	if err != nil {
		return err
	}

	srv.auditExporter = exporter

	h := srv.handlers
	return srv.Visit(ctx,
		registrar.NewAnalytic(h.Analytic, audit),
		registrar.NewCommunication(h.Communication, audit),
		registrar.NewGreeter(h.Greeter, audit),
		registrar.NewIAM(h.IAM, audit),
		registrar.NewSecurity(h.Security, audit),
		registrar.NewTraffic(h.Traffic, audit),
		registrar.NewConsole(h.Console, audit),
	)
}

// useNotifications serves the notification stream of the communication
// handler as server-sent events, authorized as on the network.
func (srv *Server) useNotifications() {
	notifications, conn := clients.NewLocalCommunication(
		srv.handlers.Communication, interceptor.LocalOptions()...)
	srv.notifications = conn

	handlers.RegisterServerSentEvents(srv.server.HTTPMux(), notifications)
}

// useMiddleware loads the middleware of the api server.
func (srv *Server) useMiddleware(conf *settingpb.Config) {
	srv.server.Use(middleware.Logging)
	// before any handler reads the body, so after Logging to log the 413
	srv.server.Use(middleware.BodyLimit(middleware.MaxBodyBytes))

	origins := passkey.ClientOrigins(conf)
	if len(origins) == 0 {
		szlog.Warnf("no SZ_CLIENT_ORIGIN: cross origin calls are refused")
	}

	srv.server.Use(middleware.CORS(origins))
	srv.server.Use(middleware.SwaggerDefaultRoot)
	// security and traffic are left out: the expressions of their rules
	// legitimately carry attack patterns and would be rejected.
	srv.server.Use(middleware.Scope(middleware.Injection, _scope...))
}
