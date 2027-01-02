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

// Package main provides the entry point for the Sentinez.
package main

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szdef/code"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	"github.com/sentinez/core/szrunner"
	"github.com/sentinez/sentinez/pkg/apps/apiserver"
	"github.com/sentinez/sentinez/pkg/apps/apiserver/config"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
	"github.com/sentinez/sentinez/pkg/apps/cron"
)

// This is the sentinez apiserver application, it will automatically
// connect to other services via gRPC. Run the application along with
// other services in the cmd/ directory.The application provides APIs
// for users through a single HTTP gateway following the REST API standard.
// The application uses gRPC to connect to other services.Additionally,
// the system provides a Swagger UI interface for users to easily interact
// with the system through a web interface.
//
// Run the application using the Makefile command
//
//	make sz.apiserver.run // start sentinez apiserver
//	make sz.<service>.run // start service
func main() {
	if err := run(); err != nil {
		szlog.Fatal(err)
	}
}

func run() error {
	r, err := szrunner.New(config.Config, code.Code)
	if err != nil {
		return err
	}

	conf, err := config.Config()
	if err != nil {
		return err
	}

	ctx := context.Background()
	if conf.GetFlag().GetResetSuperAdmin() {
		return controlplane.ResetSuperAdmin(ctx, conf)
	}

	// one set of control plane handlers for the process: the apiserver
	// serves them, the cron jobs call them.
	handlers, err := controlplane.NewHandlers(ctx, conf)
	if err != nil {
		return fmt.Errorf("controlplane: %w", err)
	}

	return r.Run(ctx,
		szrunner.NewApp(app(handlers)),
		szrunner.NewApp(cronApp(handlers)),
	)
}

func app(
	handlers *controlplane.Handlers,
) func(*szrunner.Context[apiserver.Server]) {
	return func(c *szrunner.Context[apiserver.Server]) {
		c.Inject(grpcgateway.NewServer, apiserver.New,
			func() *controlplane.Handlers { return handlers })

		c.Serve(func(ctx context.Context, server *apiserver.Server) error {
			return server.Start(ctx)
		})

		c.Serve(func(ctx context.Context, _ *apiserver.Server) error {
			return handlers.Run(ctx)
		})

		c.OnStop(func(ctx context.Context, server *apiserver.Server) error {
			return server.Shutdown(ctx)
		})
	}
}

// cronApp runs the periodic jobs of cron.Jobs; Run returns once ctx is
// done and the runs in flight have ended.
func cronApp(
	handlers *controlplane.Handlers,
) func(*szrunner.Context[cron.Server]) {
	return func(c *szrunner.Context[cron.Server]) {
		c.Inject(func() (*cron.Server, error) {
			return cron.New(handlers, cron.Jobs()...)
		})

		c.Serve(func(ctx context.Context, server *cron.Server) error {
			return server.Run(ctx)
		})
	}
}
