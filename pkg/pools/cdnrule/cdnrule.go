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

// Package cdnrule pools the CDN rule events of the edge.
package cdnrule

import (
	"io"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsync"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
)

var (
	_ io.Closer = (*CDNRuleEvent)(nil)

	_pool = szsync.NewPoolCtr(func() *CDNRuleEvent {
		return &CDNRuleEvent{
			CDNRuleEvent: &deliveryrulepb.CDNRuleEvent{},
		}
	})
)

// CDNRuleEvent a pooled deliveryrulepb.CDNRuleEvent: Close gives
// it back.
type CDNRuleEvent struct {
	*deliveryrulepb.CDNRuleEvent
}

func (e *CDNRuleEvent) Close() error {
	Release(e)

	return nil
}

// Acquire returns a cleared event with a new id.
func Acquire() *CDNRuleEvent {
	obj := _pool.Get()
	obj.Id = szrand.NewULID(prefix.CDNRuleEvent)

	return obj
}

// Release resets obj and puts it back in the pool.
func Release(obj *CDNRuleEvent) {
	obj.ResetVT()
	_pool.Put(obj)
}
