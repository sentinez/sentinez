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

package memory

import (
	"errors"
	"fmt"
	"time"

	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/pkg/szruntime/szqueue"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rooms"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rulechain"
)

// _claimRefreshes how many refreshes of the waiting page an admitted
// ticket keeps its place for, until its visitor comes back for it.
const _claimRefreshes = 3

var (
	// errRoomNoMax a waiting room that admits no one
	errRoomNoMax = errors.New("maxConcurrent must be at least 1")
	// errRoomDuration a waiting room duration that is not positive
	errRoomDuration = errors.New("must be positive")
)

// buildRooms the active waiting rooms of s by priority, stored nowhere;
// none when s runs none.
func buildRooms(s *edgepb.Setting) ([]rooms.Config, error) {
	return rulechain.Build(s.GetDelivery().GetWaitingRooms(), buildRoom)
}

// buildRoom the waiting room of rule.
func buildRoom(rule *deliveryrulepb.WaitingRoomRule) (rooms.Config, error) {
	c, err := roomConfig(rule)
	if err != nil {
		return rooms.Config{},
			fmt.Errorf("waiting room %q: %w", rule.GetName(), err)
	}

	return c, nil
}

// roomConfig the setting of the waiting room of rule.
func roomConfig(rule *deliveryrulepb.WaitingRoomRule) (rooms.Config, error) {
	if rule.GetMaxConcurrent() < 1 {
		return rooms.Config{}, errRoomNoMax
	}

	idle, err := roomDuration("sessionDuration", rule.GetSessionDuration())
	if err != nil {
		return rooms.Config{}, err
	}

	refresh, err := roomDuration("refreshInterval",
		rule.GetRefreshInterval())
	if err != nil {
		return rooms.Config{}, err
	}

	return rooms.Config{
		Id:   rule.GetId(),
		Name: rule.GetName(),
		Eval: szrule.NewUntaggedEval(rule.GetId(), rule.GetExpr()),
		Limits: szqueue.Limits{
			Max:   int(rule.GetMaxConcurrent()),
			Idle:  idle,
			Claim: _claimRefreshes * refresh,
		},
		Message: rule.GetMessage(),
		Refresh: refresh,
	}, nil
}

// roomDuration parses value, the waiting room duration name.
func roomDuration(name, value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}

	if d <= 0 {
		return 0, fmt.Errorf("%s: %w", name, errRoomDuration)
	}

	return d, nil
}
