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

package main

import (
	"context"

	"github.com/sentinez/core/szrunner"
	"github.com/sentinez/pkg/szdef/code"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/sentinez/pkg/apps/dmz/dataplane"
	"github.com/sentinez/sentinez/pkg/apps/dmz/dataplane/config"
	"github.com/sentinez/sentinez/pkg/interceptor"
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

func app(c *szrunner.Context[dataplane.Server]) {
	c.Inject(interceptor.ServiceOptions, dataplane.New)

	c.Serve(func(_ context.Context, server *dataplane.Server) error {
		return server.Start()
	})

	c.OnStop(func(ctx context.Context, server *dataplane.Server) error {
		return server.Stop(ctx)
	})
}
