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
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/tenant"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

// _localCDNCacheSize is the CDN cache of a local store: 64 MiB.
const _localCDNCacheSize = 64 << 20

// _localCDNCacheShare is the share of it each tenant may fill, in percent.
const _localCDNCacheShare = 100

// NewLocal returns a store of this process alone, outside the cluster,
// serving settings through the reverse proxies maker makes: for the
// tests and benchmarks of the chain. A setting that fails to load is
// logged and not served, as on an edge.
func NewLocal(maker szhttp.ReverseMaker, settings ...*edgepb.Setting) *Memory {
	return newLocal(maker, nil, settings...)
}

func newLocal(maker szhttp.ReverseMaker, store settingstore.Store,
	settings ...*edgepb.Setting) *Memory {
	m := newMemory(sources.New(&cluster.Cluster{}, store), &space.Builder{
		Upstream: upstream.Maker{
			Reverse: maker, MaxConns: defaults.UpstreamMaxConns,
		},
	}, tenant.Limits{},
		cdncache.NewMemory(_localCDNCacheSize, _localCDNCacheShare), "")

	for _, s := range settings {
		m.load("", s)
	}

	return m
}

// NewLocalStore is NewLocal with the settings of szctl kept in store, ready
// to be managed: for the tests of the gRPC service.
func NewLocalStore(maker szhttp.ReverseMaker,
	store settingstore.Store) *Memory {
	m := newLocal(maker, store)
	m.watch()
	m.readyOnce.Do(func() { close(m.ready) })

	return m
}

// LoadFile loads s as the setting of the proxy.yaml of this edge.
func (m *Memory) LoadFile(s *edgepb.Setting) {
	m.src.Locals.Store(sources.Namespace(s), s)
	m.loadLocal(s)
}
