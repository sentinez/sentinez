// Copyright 2026 Sentinéz Labs.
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
	"context"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/protobuf/proto"
)

// CentralSink returns the sink of the tables of centraldata, for a term
// that never ends.
func (m *Memory) CentralSink() *CentralSink {
	return m.CentralSinkOf(context.Background())
}

// CentralSinkOf returns the sink of the tables of centraldata for the
// leader whose term ends with ctx: it writes nothing more once ctx is done.
func (m *Memory) CentralSinkOf(ctx context.Context) *CentralSink {
	return &CentralSink{m: m, term: ctx, rows: make(rows),
		unknown: make(map[rowKey][]string),
		settled: make(map[string]*edgepb.Setting)}
}

// store writes st as the setting of resource id, and keeps what the map
// holds then, for markOverwritten: the setting it already held when st is
// equal to it, else st.
func (c *CentralSink) store(ctx context.Context, id string,
	st *edgepb.Setting) error {
	err := c.m.src.central.Store(ctx, id, st)

	c.settled[id] = st
	if cur, _ := c.m.src.central.Load(id); proto.Equal(cur, st) {
		c.settled[id] = cur
	}

	return err
}

// markOverwritten adds to dirty the resources whose setting in the map is
// no longer the one this sink wrote. A deposed leader that has not noticed
// it yet still writes the older rows it holds, and the map keeps the last
// write: the rows of this sink did not change, so diff misses it.
func (c *CentralSink) markOverwritten(dirty map[string]struct{}) {
	for id, st := range c.settled {
		if cur, _ := c.m.src.central.Load(id); cur != st {
			dirty[id] = struct{}{}
		}
	}
}
