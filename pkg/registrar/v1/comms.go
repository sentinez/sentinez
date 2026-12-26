// Copyright 2026 Sentinéz Labs.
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

package registrar

import (
	"context"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*Comms)(nil)

// Comms registers the comms service to the gateway.
type Comms struct {
	server       commspb.CommsServiceServer
	roles        interceptor.RoleChecker
	interceptors []grpc.UnaryServerInterceptor
}

// NewComms creates the registrar of the comms service.
func NewComms(
	server commspb.CommsServiceServer,
	roles interceptor.RoleChecker,
	interceptors ...grpc.UnaryServerInterceptor,
) *Comms {
	return &Comms{server: server, roles: roles,
		interceptors: interceptors}
}

// AcceptFromEndpoint implements grpcgateway.ServiceRegistrar.
func (c *Comms) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {
	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		commspb.GetMetaCommsServiceKey(),
		identity.Comms,
		commspb.RegisterCommsServiceHandlerFromEndpoint,
	)
}

// Accept implements grpcgateway.ServiceRegistrar.
func (c *Comms) Accept(ctx context.Context,
	server grpcgateway.Server) error {
	// a local conn, unlike RegisterCommsServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(c.roles, c.interceptors)...)
	commspb.RegisterCommsServiceServer(conn, c.server)

	return commspb.RegisterCommsServiceHandlerClient(ctx,
		server.RuntimeMux(),
		commspb.NewCommsServiceClient(conn),
	)
}
