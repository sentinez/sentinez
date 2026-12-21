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

package securityrepos

import (
	"context"

	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
)

// IBot stores the known bots, which belong to no tenant.
type IBot interface {
	// Create stores bot under a new id.
	Create(ctx context.Context, bot *observepb.Bot) (*observepb.Bot, error)
	Get(ctx context.Context, id string) (*observepb.Bot, error)
	// Update writes the columns of the fields of bot paths names.
	Update(ctx context.Context, bot *observepb.Bot, paths []string) error
	Delete(ctx context.Context, id string) error

	List(ctx context.Context, req *securitypb.ListBotsRequest,
	) ([]*observepb.Bot, int64, error)
}
