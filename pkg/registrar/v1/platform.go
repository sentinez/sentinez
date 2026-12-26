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

package registrar

import (
	"context"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*platform)(nil)

// NewPlatform creates a new platform service registrar.
func NewPlatform(
	srv platformpb.PlatformServiceServer,
	roles interceptor.RoleChecker,
	interceptors ...grpc.UnaryServerInterceptor,
) grpcgateway.ServiceRegistrar {
	return &platform{server: srv, roles: roles,
		interceptors: interceptors}
}

// platform is the platform service registrar.
type platform struct {
	server       platformpb.PlatformServiceServer
	roles        interceptor.RoleChecker
	interceptors []grpc.UnaryServerInterceptor
}

// AcceptFromEndpoint implements httpx.ServiceRegistrar.
func (p *platform) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {

	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		platformpb.GetMetaPlatformServiceKey(),
		identity.Platform,
		platformpb.RegisterPlatformServiceHandlerFromEndpoint,
	)
}

// Accept to visit the platform service.
func (p *platform) Accept(ctx context.Context,
	server grpcgateway.Server) error {

	// a local conn, unlike RegisterPlatformServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(p.roles, p.interceptors)...)
	platformpb.RegisterPlatformServiceServer(conn, p.server)

	return platformpb.RegisterPlatformServiceHandlerClient(ctx,
		server.RuntimeMux(),
		platformpb.NewPlatformServiceClient(conn),
	)
}
