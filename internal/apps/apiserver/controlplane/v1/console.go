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

package controlplane

import (
	"context"

	"github.com/sentinez/core/szgrpc/client/identity"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*console)(nil)

// NewConsole creates a new console service registrar.
func NewConsole(
	srv consolepb.ConsoleServiceServer,
	interceptors ...grpc.UnaryServerInterceptor,
) grpcgateway.ServiceRegistrar {
	return &console{server: srv, interceptors: interceptors}
}

// console is the console service registrar.
type console struct {
	server       consolepb.ConsoleServiceServer
	interceptors []grpc.UnaryServerInterceptor
}

// AcceptFromEndpoint implements httpx.ServiceRegistrar.
func (c *console) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {

	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		consolepb.GetMetaConsoleServiceKey(),
		identity.Console,
		consolepb.RegisterConsoleServiceHandlerFromEndpoint,
	)
}

// Accept to visit the console service.
func (c *console) Accept(ctx context.Context, server grpcgateway.Server) error {

	// a local conn, unlike RegisterConsoleServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(c.interceptors)...)
	consolepb.RegisterConsoleServiceServer(conn, c.server)

	return consolepb.RegisterConsoleServiceHandlerClient(ctx,
		server.RuntimeMux(),
		consolepb.NewConsoleServiceClient(conn),
	)
}
