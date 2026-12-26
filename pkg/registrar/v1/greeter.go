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

// Package services provides all service declare.
package registrar

import (
	"context"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	greeterpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/greeter/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*Greeter)(nil)

// NewGreeter creates a new greeter service to register handler to gateway
func NewGreeter(
	server greeterpb.GreeterServiceServer,
	roles interceptor.RoleChecker,
	interceptors ...grpc.UnaryServerInterceptor,
) *Greeter {
	return &Greeter{server: server, roles: roles,
		interceptors: interceptors}
}

// Greeter represents the Greeter service
type Greeter struct {
	server       greeterpb.GreeterServiceServer
	roles        interceptor.RoleChecker
	interceptors []grpc.UnaryServerInterceptor
}

// AcceptFromEndpoint implements httpgw.ServiceRegistrar.
func (g *Greeter) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {

	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		greeterpb.GetMetaGreeterServiceKey(),
		identity.Greeter,
		greeterpb.RegisterGreeterServiceHandlerFromEndpoint,
	)
}

// Accept accepts the greeter service
func (g *Greeter) Accept(ctx context.Context, server grpcgateway.Server) error {

	// a local conn, unlike RegisterGreeterServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(g.roles, g.interceptors)...)
	greeterpb.RegisterGreeterServiceServer(conn, g.server)

	return greeterpb.RegisterGreeterServiceHandlerClient(ctx,
		server.RuntimeMux(),
		greeterpb.NewGreeterServiceClient(conn),
	)
}
