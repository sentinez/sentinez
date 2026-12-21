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

package platformrepos

import (
	"context"

	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

// IDomainRoute stores the routes of the domains to the edge clusters, one
// per resource, under the id DomainRouteId gives it.
//
//nolint:lll
type IDomainRoute interface {
	// Upsert inserts route, or replaces the one of the same id.
	Upsert(ctx context.Context, route *platformpb.DomainRoute) error
	Delete(ctx context.Context, id string) error

	// List returns the routes of the resources resourceIds, of every
	// resource without one.
	List(ctx context.Context, resourceIds []string) ([]*platformpb.DomainRoute, error)
	// CountTargeting counts the routes with a target on the cluster.
	CountTargeting(ctx context.Context, clusterId string) (int64, error)
}
