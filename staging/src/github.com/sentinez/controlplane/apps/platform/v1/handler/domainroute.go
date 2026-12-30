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

package platformhandler

import (
	"context"

	"github.com/sentinez/common/szlog"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

// ListDomainRoute implements platformpb.PlatformServiceServer.
func (t *Tenant) ListDomainRoute(ctx context.Context,
	req *platformpb.ListDomainRouteRequest,
) (*platformpb.ListDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.ListDomainRoute] req = %v", req)

	return t.svc.ListDomainRoute(ctx, req)
}

// SetDomainRoute implements platformpb.PlatformServiceServer.
func (t *Tenant) SetDomainRoute(ctx context.Context,
	req *platformpb.SetDomainRouteRequest,
) (*platformpb.SetDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.SetDomainRoute] req = %v", req)

	return t.svc.SetDomainRoute(ctx, req)
}

// DeleteDomainRoute implements platformpb.PlatformServiceServer.
func (t *Tenant) DeleteDomainRoute(ctx context.Context,
	req *platformpb.DeleteDomainRouteRequest,
) (*platformpb.DeleteDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.DeleteDomainRoute] req = %v", req)

	return t.svc.DeleteDomainRoute(ctx, req)
}
