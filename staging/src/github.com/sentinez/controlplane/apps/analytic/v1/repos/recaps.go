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
	"time"

	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// IRecap the repository of the monthly recaps of the tenants.
type IRecap interface {
	// Create stores model under a new id; szerror.ErrAlreadyExists when
	// its tenant has a recap of the month.
	Create(ctx context.Context,
		model *analyticpb.Recap) (*analyticpb.Recap, error)
	Get(ctx context.Context, id string) (*analyticpb.Recap, error)
	// GetByPeriod the recap of the tenant of the month starting at start.
	GetByPeriod(ctx context.Context, tenantId string,
		start time.Time) (*analyticpb.Recap, error)
	// Recapped those of tenantIds having a recap of the month starting at
	// start.
	Recapped(ctx context.Context, tenantIds []string,
		start time.Time) ([]string, error)

	// List the recaps of req, the latest month first, and their number
	// when its page asks.
	List(ctx context.Context, req *analyticpb.ListRecapsRequest,
	) ([]*analyticpb.Recap, int64, error)
}
