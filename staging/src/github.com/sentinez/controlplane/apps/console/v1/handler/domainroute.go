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

package consolehandler

import (
	"context"

	"github.com/sentinez/pkg/szlog"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
)

// ListDomainRoute implements consolepb.ConsoleServiceServer.
func (t *Tenant) ListDomainRoute(ctx context.Context,
	req *consolepb.ListDomainRouteRequest,
) (*consolepb.ListDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.ListDomainRoute] req = %v", req)

	return t.svc.ListDomainRoute(ctx, req)
}

// SetDomainRoute implements consolepb.ConsoleServiceServer.
func (t *Tenant) SetDomainRoute(ctx context.Context,
	req *consolepb.SetDomainRouteRequest,
) (*consolepb.SetDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.SetDomainRoute] req = %v", req)

	return t.svc.SetDomainRoute(ctx, req)
}

// DeleteDomainRoute implements consolepb.ConsoleServiceServer.
func (t *Tenant) DeleteDomainRoute(ctx context.Context,
	req *consolepb.DeleteDomainRouteRequest,
) (*consolepb.DeleteDomainRouteResponse, error) {

	szlog.Debugf("[Tenant.DeleteDomainRoute] req = %v", req)

	return t.svc.DeleteDomainRoute(ctx, req)
}
