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

package controlplane

import (
	"context"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	trafficpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/traffic/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/grpc"
)

var _ grpcgateway.ServiceRegistrar = (*traffic)(nil)

// NewTraffic creates a new traffic service registrar.
func NewTraffic(
	srv trafficpb.TrafficServiceServer,
	interceptors ...grpc.UnaryServerInterceptor,
) grpcgateway.ServiceRegistrar {
	return &traffic{server: srv, interceptors: interceptors}
}

// traffic is the traffic service registrar.
type traffic struct {
	server       trafficpb.TrafficServiceServer
	interceptors []grpc.UnaryServerInterceptor
}

// AcceptFromEndpoint implements httpx.ServiceRegistrar.
func (s *traffic) AcceptFromEndpoint(ctx context.Context,
	server grpcgateway.Server, appConf *settingpb.Config) error {

	return grpcgateway.RegisterServiceFromEndpoint(ctx,
		appConf,
		server.RuntimeMux(),
		trafficpb.GetMetaTrafficServiceKey(),
		identity.Traffic,
		trafficpb.RegisterTrafficServiceHandlerFromEndpoint,
	)
}

// Accept to visit the traffic service.
func (s *traffic) Accept(ctx context.Context,
	server grpcgateway.Server) error {

	// a local conn, unlike RegisterTrafficServiceHandlerServer, runs
	// interceptors, so requests are validated at the gateway.
	conn := grpcgateway.NewLocalConn(chain(s.interceptors)...)
	trafficpb.RegisterTrafficServiceServer(conn, s.server)

	return trafficpb.RegisterTrafficServiceHandlerClient(ctx,
		server.RuntimeMux(),
		trafficpb.NewTrafficServiceClient(conn),
	)
}
