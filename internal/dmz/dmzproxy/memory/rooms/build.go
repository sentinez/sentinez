// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package rooms

import (
	"errors"
	"fmt"
	"time"

	szqueue "github.com/sentinez/common/szruntime/queue"
	"github.com/sentinez/defense/szrule"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rulechain"
)

// _claimRefreshes how many refreshes of the waiting page an admitted
// ticket keeps its place for, until its visitor comes back for it.
const _claimRefreshes = 3

var (
	// errNoMax a waiting room that admits no one
	errNoMax = errors.New("maxConcurrent must be at least 1")
	// errDuration a waiting room duration that is not positive
	errDuration = errors.New("must be positive")
)

// Build the active waiting rooms of rules by priority (rulechain.Build). A
// room keeps the queue and the tickets of the one of its id in prev, the
// rooms the namespace runs, which Build does not change: see Apply.
func Build(prev Rooms, rules []*deliveryrulepb.WaitingRoomRule,
) (Rooms, error) {
	return rulechain.Build(rules,
		func(r *deliveryrulepb.WaitingRoomRule) (*Room, error) {
			room, err := newRoom(r, prev.find(r.GetId()))
			if err != nil {
				return nil, fmt.Errorf("waiting room %q: %w", r.GetName(),
					err)
			}

			return room, nil
		})
}

// find the room of id among rs, nil when there is none.
func (rs Rooms) find(id string) *Room {
	for _, room := range rs {
		if room.id == id {
			return room
		}
	}

	return nil
}

// newRoom the room of rule, with the queue and the signer of prev when
// there is one.
func newRoom(rule *deliveryrulepb.WaitingRoomRule, prev *Room,
) (*Room, error) {
	limits, refresh, err := limitsOf(rule)
	if err != nil {
		return nil, err
	}

	room := &Room{
		id:      rule.GetId(),
		name:    rule.GetName(),
		eval:    szrule.NewUntaggedEval(rule.GetId(), rule.GetExpr()),
		cookie:  CookiePrefix + rule.GetId(),
		limits:  limits,
		message: rule.GetMessage(),
		refresh: refresh,
	}

	if prev != nil {
		room.queue, room.signer = prev.queue, prev.signer
		return room, nil
	}

	room.queue, room.signer = szqueue.New(limits), newSigner()

	return room, nil
}

// limitsOf the limits of the queue of rule, and how often its waiting page
// refreshes itself.
func limitsOf(rule *deliveryrulepb.WaitingRoomRule,
) (szqueue.Limits, time.Duration, error) {
	if rule.GetMaxConcurrent() < 1 {
		return szqueue.Limits{}, 0, errNoMax
	}

	idle, err := duration("sessionDuration", rule.GetSessionDuration())
	if err != nil {
		return szqueue.Limits{}, 0, err
	}

	refresh, err := duration("refreshInterval", rule.GetRefreshInterval())
	if err != nil {
		return szqueue.Limits{}, 0, err
	}

	return szqueue.Limits{
		Max:   int(rule.GetMaxConcurrent()),
		Idle:  idle,
		Claim: _claimRefreshes * refresh,
	}, refresh, nil
}

// duration parses value, the waiting room duration name.
func duration(name, value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}

	if d <= 0 {
		return 0, fmt.Errorf("%s: %w", name, errDuration)
	}

	return d, nil
}
