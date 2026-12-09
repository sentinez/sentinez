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

package cluster

import (
	"fmt"

	"github.com/olric-data/olric"
	"github.com/olric-data/olric/config"
)

// LRU bounds the DMap Name to MaxInuse bytes on each node, the least
// recently used entries evicted past it.
type LRU struct {
	Name     string
	MaxInuse int
}

// DMap the distributed map name of the cluster, read and written through
// this node: no client connection, the node reaches the owners of the
// keys over the connections of the cluster. Olric opens none before the
// node is ready.
func (c *Cluster) DMap(name string) (olric.DMap, error) {
	dm, err := c.client.NewDMap(name)
	if err != nil {
		return nil, fmt.Errorf("cluster: dmap %s: %w", name, err)
	}

	return dm, nil
}

// bound sets the DMaps of lrus in conf.
func bound(conf *config.Config, lrus []LRU) {
	if len(lrus) == 0 {
		return
	}

	if conf.DMaps.Custom == nil {
		conf.DMaps.Custom = make(map[string]config.DMap, len(lrus))
	}

	for _, l := range lrus {
		conf.DMaps.Custom[l.Name] = config.DMap{
			MaxInuse:       l.MaxInuse,
			EvictionPolicy: config.LRUEviction,
		}
	}
}
