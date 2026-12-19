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

// Package main runs the MCP server of Sentinez, mcp.Server: the tools of
// integration/mcp over streamable HTTP at SZ_ADDRESS (default
// defaults.MCPAddress) + mcp.Path, to try them from an MCP client.
//
//	make sz.mcp.run
package main

import (
	"context"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szrunner"
	"github.com/sentinez/pkg/szdef/szcode"
	"github.com/sentinez/pkg/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/apps/integration/mcp"
	"github.com/sentinez/sentinez/pkg/apps/integration/mcp/config"
)

func main() {
	if err := run(); err != nil {
		szlog.Fatal(err)
	}
}

func run() error {
	r, err := szrunner.New(config.Config, szcode.Code)
	if err != nil {
		return err
	}

	return r.Run(context.Background(), szrunner.NewApp(app))
}

func app(c *szrunner.Context[mcp.Server]) {
	c.Inject(mcp.NewServer)

	c.Serve(func(_ context.Context, server *mcp.Server) error {
		conf, err := config.Config()
		if err != nil {
			return err
		}

		// with a certificate it serves HTTPS
		flag := conf.GetFlag()
		return server.Start(
			conf.GetDefault(settingpb.Sz_SZ_ADDRESS, defaults.MCPAddress),
			szhttp.WithCertificate(flag.GetCertFile(), flag.GetCertKeyFile()))
	})

	c.OnStop(func(ctx context.Context, server *mcp.Server) error {
		return server.Shutdown(ctx)
	})
}
