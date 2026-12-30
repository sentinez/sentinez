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

// Package waitingroom pools the waiting room events of the edge.
package waitingroom

import (
	"io"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsync"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
)

var (
	_ io.Closer = (*WaitingRoomEvent)(nil)

	_pool = szsync.NewPoolCtr(func() *WaitingRoomEvent {
		return &WaitingRoomEvent{
			WaitingRoomEvent: &deliveryrulepb.WaitingRoomEvent{},
		}
	})
)

// WaitingRoomEvent a pooled deliveryrulepb.WaitingRoomEvent: Close gives
// it back.
type WaitingRoomEvent struct {
	*deliveryrulepb.WaitingRoomEvent
}

func (e *WaitingRoomEvent) Close() error {
	Release(e)

	return nil
}

// Acquire returns a cleared event with a new id.
func Acquire() *WaitingRoomEvent {
	obj := _pool.Get()
	obj.Id = szrand.NewULID(prefix.WaitingRoomEvent)

	return obj
}

// Release resets obj and puts it back in the pool.
func Release(obj *WaitingRoomEvent) {
	obj.ResetVT()
	_pool.Put(obj)
}
