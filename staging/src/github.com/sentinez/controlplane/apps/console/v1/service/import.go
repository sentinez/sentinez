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

package consolesvc

import (
	"context"
	"fmt"

	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// ImportResource stores the resource of a proxy.yaml: tenant, whose name and
// plan are updated when it exists, and the resource of srv, with the
// traffic control of the file, under its resource id, replaced so that
// importing again updates it. The resource is keyed by srv.namespace,
// else srv.domain: errNoNamespace without either.
func (svc *Service) ImportResource(ctx context.Context,
	tenant *consolepb.Tenant, srv *edgepb.Resource,
	traffic *edgepb.TrafficControl) error {

	rsrc, err := resourceOf(srv)
	if err != nil {
		return err
	}

	rsrc.TrafficControl = traffic

	if err = svc.claim(ctx, rsrc); err != nil {
		return err
	}

	rsrc.TenantId = tenant.GetId()
	rsrc.Status = typepb.Status_STATUS_ACTIVE

	return svc.tx.Do(ctx, func(ctx context.Context) error {
		if err := svc.tenant.Upsert(ctx, tenant); err != nil {
			return fmt.Errorf("tenant.Upsert: %w", err)
		}

		if err := svc.resource.Upsert(ctx, rsrc); err != nil {
			return fmt.Errorf("resource.Upsert: %w", err)
		}

		return nil
	})
}
