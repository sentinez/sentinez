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
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*security)(nil)

// NewSecurity creates a new security service registrar.
func NewSecurity(
	srv securitypb.SecurityServiceServer,
	roles interceptor.RoleChecker,
	interceptors ...grpc.UnaryServerInterceptor,
) grpcgateway.ServiceRegistrar {
	return &security{server: srv, roles: roles,
		interceptors: interceptors}
}

// security is the security service registrar.
type security struct {
	server       securitypb.SecurityServiceServer
	roles        interceptor.RoleChecker
	interceptors []grpc.UnaryServerInterceptor
}

// AcceptFromEndpoint implements httpx.ServiceRegistrar.
func (s *security) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {

	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		securitypb.GetMetaSecurityServiceKey(),
		identity.Security,
		securitypb.RegisterSecurityServiceHandlerFromEndpoint,
	)
}

// Accept to visit the security service.
func (s *security) Accept(ctx context.Context,
	server grpcgateway.Server) error {

	// a local conn, unlike RegisterSecurityServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(s.roles, s.interceptors)...)
	securitypb.RegisterSecurityServiceServer(conn, s.server)

	return securitypb.RegisterSecurityServiceHandlerClient(ctx,
		server.RuntimeMux(),
		securitypb.NewSecurityServiceClient(conn),
	)
}
