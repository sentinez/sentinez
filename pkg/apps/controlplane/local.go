// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package controlplane

import (
	"github.com/sentinez/core/szgrpc/grpcgateway"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	greeterpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/greeter/v1"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
)

// Clients the RPC clients of the control plane, over the in-process conn
// of Handlers.Local.
type Clients struct {
	Analytic analyticpb.AnalyticServiceClient
	Comms    commspb.CommsServiceClient
	Greeter  greeterpb.GreeterServiceClient
	IAM      iampb.IdentityAccessManagementServiceClient
	Security securitypb.SecurityServiceClient
	Delivery deliverypb.DeliveryServiceClient
	Platform platformpb.PlatformServiceClient
}

// Local returns the clients of the handlers of h over one in-process conn
// with opts, e.g. the interceptors that authorize the calls as on the
// network, and the conn to close: it ends their streams.
func (h *Handlers) Local(
	opts ...grpcgateway.LocalOption,
) (*Clients, *grpcgateway.LocalConn) {
	conn := grpcgateway.NewLocalConn(opts...)
	analyticpb.RegisterAnalyticServiceServer(conn, h.Analytic)
	commspb.RegisterCommsServiceServer(conn, h.Comms)
	greeterpb.RegisterGreeterServiceServer(conn, h.Greeter)
	iampb.RegisterIdentityAccessManagementServiceServer(conn, h.IAM)
	securitypb.RegisterSecurityServiceServer(conn, h.Security)
	deliverypb.RegisterDeliveryServiceServer(conn, h.Delivery)
	platformpb.RegisterPlatformServiceServer(conn, h.Platform)

	return &Clients{
		Analytic: analyticpb.NewAnalyticServiceClient(conn),
		Comms:    commspb.NewCommsServiceClient(conn),
		Greeter:  greeterpb.NewGreeterServiceClient(conn),
		IAM:      iampb.NewIdentityAccessManagementServiceClient(conn),
		Security: securitypb.NewSecurityServiceClient(conn),
		Delivery: deliverypb.NewDeliveryServiceClient(conn),
		Platform: platformpb.NewPlatformServiceClient(conn),
	}, conn
}
