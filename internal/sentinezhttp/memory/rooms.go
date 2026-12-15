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

	"github.com/sentinez/pkg/szqueue"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rooms"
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

// buildRoom the waiting room of s, stored nowhere; nil when s runs none.
func buildRoom(s *edgepb.Setting) (*rooms.Config, error) {
	room := s.GetTrafficControl().GetWaitingRoom()
	if room.GetStatus() != typepb.Status_STATUS_ACTIVE {
		return nil, nil
	}

	if room.GetMaxConcurrent() < 1 {
		return nil, fmt.Errorf("waiting room: %w", errRoomNoMax)
	}

	idle, err := roomDuration("sessionDuration", room.GetSessionDuration())
	if err != nil {
		return nil, err
	}

	refresh, err := roomDuration("refreshInterval",
		room.GetRefreshInterval())
	if err != nil {
		return nil, err
	}

	return &rooms.Config{
		Limits: szqueue.Limits{
			Max:   int(room.GetMaxConcurrent()),
			Idle:  idle,
			Claim: _claimRefreshes * refresh,
		},
		Message: room.GetMessage(),
		Refresh: refresh,
	}, nil
}

// roomDuration parses value, the waiting room duration name.
func roomDuration(name, value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("waiting room: %s: %w", name, err)
	}

	if d <= 0 {
		return 0, fmt.Errorf("waiting room: %s: %w", name, errRoomDuration)
	}

	return d, nil
}
