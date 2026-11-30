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

package analyticrepos

import (
	"context"

	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// IDashboard the repository of the dashboards.
type IDashboard interface {
	// Create stores model under a new id.
	Create(ctx context.Context,
		model *analyticpb.Dashboard) (*analyticpb.Dashboard, error)
	// Update writes the columns of the fields of model paths names, as
	// szprotobuf.ApplyMask returns them; a path of no column is skipped.
	Update(ctx context.Context, model *analyticpb.Dashboard,
		paths []string) error
	Get(ctx context.Context, id string) (*analyticpb.Dashboard, error)
	Delete(ctx context.Context, id string) error

	// List the dashboards of req, and their number when its page asks.
	List(ctx context.Context, req *analyticpb.ListDashboardsRequest,
	) ([]*analyticpb.Dashboard, int64, error)
}
