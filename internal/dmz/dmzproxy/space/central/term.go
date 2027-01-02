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

package central

import (
	"context"

	"github.com/sentinez/common/szdef/normalize"
	sztable "github.com/sentinez/common/szstorage/table"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
	"google.golang.org/protobuf/proto"
)

// NewSink the sink of the tables of centraldata, writing to src, for the
// leader whose term ends with ctx: it writes nothing more once ctx is done.
func NewSink(ctx context.Context, src *sources.Sources) *Sink {
	return &Sink{src: src, term: ctx, rows: make(rows),
		unknown: make(map[rowKey][]string),
		settled: make(map[string]*edgepb.Setting),
		bases:   make(map[string]*edgepb.Setting)}
}

// store writes st as the setting of resource id, and keeps what the map
// holds then, for markOverwritten: the setting it already held when st is
// equal to it, else st.
func (c *Sink) store(ctx context.Context, id string,
	st *edgepb.Setting) error {
	err := c.src.Central.Store(ctx, id, st)

	c.settled[id] = st
	if cur, _ := c.src.Central.Load(id); proto.Equal(cur, st) {
		c.settled[id] = cur
	}

	return err
}

// markOverwritten adds to dirty the resources whose setting in the map is
// no longer the one this sink wrote. A deposed leader that has not noticed
// it yet still writes the older rows it holds, and the map keeps the last
// write: the rows of this sink did not change, so diff misses it.
func (c *Sink) markOverwritten(dirty map[string]struct{}) {
	for id, st := range c.settled {
		if cur, _ := c.src.Central.Load(id); cur != st {
			dirty[id] = struct{}{}
		}
	}
}

// keepBase returns the lower setting res, the resource id, is built over, and
// keeps it for markRebased.
func (c *Sink) keepBase(id string, res *platformpb.Resource,
	live bool) *edgepb.Setting {
	if !live {
		delete(c.bases, id)

		return nil
	}

	_, base := c.src.Lower(normalize.TenantNamespace(res))
	c.bases[id] = base

	return base
}

// markRebased adds to dirty the resources of next whose lower setting, the
// one of szctl or the file, changed since they were built: they have its
// scripts and its ruleset, and their rows did not change, so diff misses it.
func (c *Sink) markRebased(dirty map[string]struct{}, next rows) {
	lowers := c.src.Lowers()

	for id := range next[sztable.PlatformResources] {
		res, live := liveResource(next, id)
		if live && c.bases[id] != lowers[normalize.TenantNamespace(res)] {
			dirty[id] = struct{}{}
		}
	}
}
