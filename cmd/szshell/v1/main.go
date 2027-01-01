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

// Package main runs szshell, the shells of the console: a terminal in a
// sandbox, on one edge. It holds the socket of Docker, which is root on the
// host: run it on a host of its own.
//
//	make sz.shell.run
package main

import (
	"context"

	"github.com/sentinez/common/szdef/code"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szrunner"
	"github.com/sentinez/sentinez/pkg/apps/shell"
	"github.com/sentinez/sentinez/pkg/apps/shell/config"
)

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

	return r.Run(context.Background(), szrunner.NewApp(app))
}

func app(c *szrunner.Context[shell.Server]) {
	c.Inject(shell.New)

	c.OnStart(func(ctx context.Context, server *shell.Server) error {
		return server.Check(ctx)
	})

	c.Serve(func(ctx context.Context, server *shell.Server) error {
		server.Sweep(ctx)

		return nil
	})

	c.Serve(func(_ context.Context, server *shell.Server) error {
		return server.ServeGRPC()
	})

	c.Serve(func(_ context.Context, server *shell.Server) error {
		return server.ServeWebSocket()
	})

	c.OnStop(func(ctx context.Context, server *shell.Server) error {
		return server.Shutdown(ctx)
	})
}
