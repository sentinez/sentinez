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

package deliveryrepos

import (
	"context"

	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
)

// IWaitingRoomRule stores the waiting room rules.
type IWaitingRoomRule interface {
	Create(ctx context.Context,
		model *deliverypb.WaitingRoomRule) (*deliverypb.WaitingRoomRule, error)
	Update(ctx context.Context, model *deliverypb.WaitingRoomRule,
		paths []string) error
	Get(ctx context.Context, id string) (*deliverypb.WaitingRoomRule, error)
	Delete(ctx context.Context, id string) error

	List(ctx context.Context, req *deliverypb.ListWaitingRoomRulesRequest,
	) ([]*deliverypb.WaitingRoomRule, int64, error)
}
