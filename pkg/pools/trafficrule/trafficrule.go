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

// Package trafficrule pools the traffic rule events of the edge.
package trafficrule

import (
	"io"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsync"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
)

var (
	_ io.Closer = (*TrafficRuleEvent)(nil)

	_pool = szsync.NewPoolCtr(func() *TrafficRuleEvent {
		return &TrafficRuleEvent{
			TrafficRuleEvent: &deliveryrulepb.TrafficRuleEvent{},
		}
	})
)

// TrafficRuleEvent a pooled deliveryrulepb.TrafficRuleEvent: Close gives
// it back.
type TrafficRuleEvent struct {
	*deliveryrulepb.TrafficRuleEvent
}

func (e *TrafficRuleEvent) Close() error {
	Release(e)

	return nil
}

// Acquire returns a cleared event with a new id.
func Acquire() *TrafficRuleEvent {
	obj := _pool.Get()
	obj.Id = szrand.NewULID(prefix.TrafficRuleEvent)

	return obj
}

// Release resets obj and puts it back in the pool.
func Release(obj *TrafficRuleEvent) {
	obj.ResetVT()
	_pool.Put(obj)
}
