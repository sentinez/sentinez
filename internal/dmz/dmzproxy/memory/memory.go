// Copyright 2025 Duc-Hung Ho.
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

// Package memory keeps what the edge runs: a space.Space by namespace, built
// from the settings of its sources (sync.go, central.go, managed.go), and the
// directory resolving the hosts of the requests to them.
package memory

import (
	"context"
	"sync"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

var (
	_store  *Memory
	_lock   sync.Mutex
	_shared *cluster.Cluster
)

func New(conf *settingpb.Config) (*Memory, error) {
	_lock.Lock()
	defer _lock.Unlock()

	if _store != nil {
		return _store, nil
	}

	builder, err := newBuilder(conf)
	if err != nil {
		return nil, err
	}

	limits, err := tenantLimits(conf)
	if err != nil {
		return nil, err
	}

	store, shared, cache, err := newStores(conf)
	if err != nil {
		return nil, err
	}

	// assigned, not declared: Shutdown stops the global cluster
	_shared = shared
	_shared.Start()

	_store = newMemory(shared, builder, limits, cache,
		conf.Get(settingpb.Sz_SZ_EDGE_DOMAIN))
	_store.src.store = store

	return _store, nil
}

// newStores the store of the settings of szctl of conf, and what newShared
// returns.
func newStores(conf *settingpb.Config) (settingstore.Store,
	*cluster.Cluster, cdncache.Store, error) {
	store, err := settingstore.New(conf)
	if err != nil {
		return nil, nil, nil, err
	}

	shared, cache, err := newShared(conf)

	return store, shared, cache, err
}

// newShared the cluster of conf, and the CDN cache store of conf, which
// may be on the cluster.
func newShared(conf *settingpb.Config) (*cluster.Cluster, cdncache.Store,
	error) {
	lru, err := cdncache.OlricLRU(conf)
	if err != nil {
		return nil, nil, err
	}

	shared, err := cluster.NewCluster(conf, lru)
	if err != nil {
		return nil, nil, err
	}

	cache, err := cdncache.New(conf, shared)
	if err != nil {
		return nil, nil, err
	}

	return shared, cache, nil
}

// newMemory the store of shared; builder builds its spaces, limits bound what
// each tenant takes of it, cache keeps the CDN responses, edgeDomain is
// SZ_EDGE_DOMAIN ("" serves the custom domains only).
func newMemory(shared *cluster.Cluster, builder *space.Builder,
	limits space.Limits, cache cdncache.Store, edgeDomain string) *Memory {
	owners := newClaims()

	return &Memory{
		src:      newSources(shared),
		builder:  builder,
		spaces:   szsync.NewMap[string, *space.Space](),
		cdnCache: cache,
		tenants:  newTenants(limits),
		hosts:    newHosts(edgeDomain, owners),
		owners:   owners,
		waiting:  newWaiting(),
		failures: szsync.NewMap[string, string](),
		ready:    make(chan struct{}),
	}
}

// Memory the spaces of the namespaces this edge serves, and the settings they
// are built from.
type Memory struct {
	src sources
	// builder builds spaces, what each namespace runs
	builder *space.Builder
	spaces  *szsync.Map[string, *space.Space]
	// cdnCache keeps the responses of the CDN rules
	cdnCache cdncache.Store
	// tenants the ones of spaces; under applyMu
	tenants *tenants

	// hosts the namespaces of the hosts the edge serves
	hosts *hosts
	// owners the resource id holding each namespace
	owners *claims
	// waiting the settings refused on a namespace or domain still held
	waiting *waiting
	// failures why the setting of an owner is not loaded, until it is
	failures *szsync.Map[string, string]

	// applyMu orders the changes of the synced maps: a waiting
	// setting is not loaded over a newer one
	applyMu sync.Mutex
	// ready is closed once Sync loaded the settings of the cluster
	ready     chan struct{}
	readyOnce sync.Once
}

// sources the settings the spaces are built from.
type sources struct {
	// synced holds the settings of every edge of the cluster, by
	// resource id; each change rebuilds their spaces (sync.go)
	synced *settingSync
	// central holds the settings built from centraldata, by resource id;
	// the leader writes it through CentralSink (central.go)
	central *settingSync
	// managed holds the settings of szctl, by resource id; the leader
	// writes it from store (managed.go)
	managed *managedSync
	store   settingstore.Store
	// locals the settings of this edge's file that are not synced, by
	// namespace: loaded back when centraldata releases the namespace
	locals *szsync.Map[string, *edgepb.Setting]
	// syncedRefusals, centralRefusals and managedRefusals the settings of
	// synced, central and managed this edge does not understand
	// (refusals.go)
	syncedRefusals  *refusals
	centralRefusals *refusals
	managedRefusals *refusals
}

func newSources(shared *cluster.Cluster) sources {
	return sources{
		synced:  newSettingSync(shared, _settingsMap),
		central: newSettingSync(shared, _centralMap),
		managed: newManagedSync(shared),
		locals:  szsync.NewMap[string, *edgepb.Setting](),

		syncedRefusals:  newRefusals("synced"),
		centralRefusals: newRefusals("centraldata"),
		managedRefusals: newRefusals("szctl"),
	}
}

// Shutdown stops following the sources, then the cluster.
func (m *Memory) Shutdown(ctx context.Context) error {
	if _shared == nil {
		return nil
	}

	if err := m.src.synced.Close(); err != nil {
		szlog.Warnf("edge: close settings sync: %v", err)
	}

	if err := m.src.central.Close(); err != nil {
		szlog.Warnf("edge: close centraldata sync: %v", err)
	}

	if err := m.src.managed.Close(); err != nil {
		szlog.Warnf("edge: close szctl settings sync: %v", err)
	}

	// before the cluster: an Olric cache writes through its node
	if err := m.cdnCache.Close(ctx); err != nil {
		szlog.Warnf("edge: close cdn cache: %v", err)
	}

	return _shared.Shutdown(ctx)
}

// Cluster the Olric cluster this edge belongs to.
func (m *Memory) Cluster() *cluster.Cluster {
	if m == nil {
		return nil
	}

	return _shared
}

// CDNCache the store of the responses the CDN rules cache.
func (m *Memory) CDNCache() cdncache.Store {
	if m == nil {
		return nil
	}

	return m.cdnCache
}

// Space what namespace ns runs, false when the edge serves none.
func (m *Memory) Space(ns string) (*space.Space, bool) {
	return m.spaces.Load(ns)
}

// Setting the setting namespace ns runs, szerror.ErrNotFound when the edge
// serves none. It is shared and must not be modified.
func (m *Memory) Setting(ns string) (*edgepb.Setting, error) {
	s, ok := m.Space(ns)
	if !ok {
		return nil, szerror.ErrNotFound
	}

	return s.Setting, nil
}
