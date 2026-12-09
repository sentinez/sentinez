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
	"strconv"

	"github.com/olric-data/olric"
	"github.com/olric-data/olric/config"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// CDNMap is the DMap of the CDN cache, bounded on each node by
// CDNCacheSize and evicting its least recently used entries.
const CDNMap = "sz.cdn"

const (
	_mib = 1 << 20
	// _defaultCDNCacheMiB is the CDN cache size without SZ_CDN_CACHE_SIZE
	_defaultCDNCacheMiB = 256
	// _maxCDNCacheMiB bounds SZ_CDN_CACHE_SIZE: 1 TiB
	_maxCDNCacheMiB = 1 << 20
)

// CDNCacheSize is the most bytes the CDN cache holds on this node,
// SZ_CDN_CACHE_SIZE in MiB: the whole cache in memory, the share of this
// node in Olric.
func CDNCacheSize(conf *settingpb.Config) (int, error) {
	key := settingpb.Sz_SZ_CDN_CACHE_SIZE

	value := conf.Get(key)
	if value == "" {
		return _defaultCDNCacheMiB * _mib, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > _maxCDNCacheMiB {
		return 0, fmt.Errorf("%s: %q: want 1 to %d (MiB)", key, value,
			_maxCDNCacheMiB)
	}

	return n * _mib, nil
}

// DMap the distributed map name of the cluster, read and written through
// this node: no client connection, the node reaches the owners of the
// keys over the connections of the cluster.
func (c *Cluster) DMap(name string) (olric.DMap, error) {
	dm, err := c.client.NewDMap(name)
	if err != nil {
		return nil, fmt.Errorf("cluster: dmap %s: %w", name, err)
	}

	return dm, nil
}

// dmaps sets the DMaps of conf from appConf: CDNMap is an LRU of
// CDNCacheSize bytes per node.
func dmaps(conf *config.Config, appConf *settingpb.Config) error {
	size, err := CDNCacheSize(appConf)
	if err != nil {
		return err
	}

	if conf.DMaps.Custom == nil {
		conf.DMaps.Custom = make(map[string]config.DMap)
	}

	conf.DMaps.Custom[CDNMap] = config.DMap{
		MaxInuse:       size,
		EvictionPolicy: config.LRUEviction,
	}

	return nil
}
