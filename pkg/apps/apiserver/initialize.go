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

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/controlplane/pkg/passkey"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	apiserverhdl "github.com/sentinez/sentinez/pkg/apps/apiserver/handlers"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"github.com/sentinez/sentinez/pkg/registrar/v1"
)

// _scope the services whose requests Injection screens: every REST prefix
// of the control plane but /security and /delivery, whose rule expressions
// legitimately carry attack patterns and would be rejected (checked against
// the OpenAPI paths by TestScopeCoversRoutes).
var _scope = []string{
	"/analytic",
	"/comms",
	"/greeter",
	"/iam",
	"/platform",
}

func (srv *Server) Initialize(
	ctx context.Context, conf *settingpb.Config) error {

	srv.useMiddleware(conf)

	// register all custom handlers to the server
	apiserverhdl.RegisterSwaggerRoutes(srv.server.HTTPMux())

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
		registrar.NewAnalytic(h.Analytic, h.Roles, audit),
		registrar.NewComms(h.Comms, h.Roles, audit),
		registrar.NewGreeter(h.Greeter, h.Roles, audit),
		registrar.NewIAM(h.IAM, h.Roles, audit),
		registrar.NewSecurity(h.Security, h.Roles, audit),
		registrar.NewDelivery(h.Delivery, h.Roles, audit),
		registrar.NewPlatform(h.Platform, h.Roles, audit),
	)
}

// useNotifications serves the notification stream of the comms
// handler as server-sent events, authorized as on the network.
func (srv *Server) useNotifications() {
	notifications, conn := clients.NewLocalComms(
		srv.handlers.Comms,
		interceptor.LocalOptions(srv.handlers.Roles)...)
	srv.notifications = conn

	apiserverhdl.RegisterServerSentEvents(srv.server.HTTPMux(), notifications)
}

// useMiddleware loads the middleware of the api server.
func (srv *Server) useMiddleware(conf *settingpb.Config) {
	srv.server.Use(apiserverhdl.Logging)
	// before any handler reads the body, so after Logging to log the 413
	srv.server.Use(apiserverhdl.BodyLimit(apiserverhdl.MaxBodyBytes))

	origins := passkey.ClientOrigins(conf)
	if len(origins) == 0 {
		szlog.Warnf("no SZ_CLIENT_ORIGIN: cross origin calls are refused")
	}

	srv.server.Use(apiserverhdl.CORS(origins))
	srv.server.Use(apiserverhdl.Scope(apiserverhdl.Injection, _scope...))
}
