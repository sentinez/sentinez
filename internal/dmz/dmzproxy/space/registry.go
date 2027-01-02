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

package space

import (
	"context"
	"sync"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/directory"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

var (
	_registry *Registry
	_lock     sync.Mutex
	_shared   *cluster.Cluster
)

// NewRegistry the registry of conf: one per process, which the next calls
// return.
func NewRegistry(conf *settingpb.Config) (*Registry, error) {
	_lock.Lock()
	defer _lock.Unlock()

	if _registry != nil {
		return _registry, nil
	}

	builder, err := newBuilder(conf)
	if err != nil {
		return nil, err
	}

	limits, err := tenantLimits(conf)
	if err != nil {
		return nil, err
	}

	store, err := settingstore.New(conf)
	if err != nil {
		return nil, err
	}

	shared, cache, err := newShared(conf)
	if err != nil {
		return nil, err
	}

	// assigned, not declared: Shutdown stops the global cluster
	_shared = shared
	_shared.Start()

	_registry = newRegistry(sources.New(shared, store), builder, limits, cache,
		conf.Get(settingpb.Sz_SZ_EDGE_DOMAIN))

	return _registry, nil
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

// newRegistry the spaces of the settings of src: builder builds them, limits
// bound what each tenant takes, cache keeps the CDN responses, edgeDomain is
// SZ_EDGE_DOMAIN ("" serves the custom domains only).
func newRegistry(src *sources.Sources, builder *Builder,
	limits tenant.Limits, cache cdncache.Store, edgeDomain string) *Registry {
	owners := directory.NewClaims()

	return &Registry{
		src:      src,
		builder:  builder,
		spaces:   szsync.NewMap[string, *Space](),
		cdnCache: cache,
		tenants:  tenant.NewTenants(limits),
		hosts:    directory.NewHosts(edgeDomain, owners),
		owners:   owners,
		waiting:  directory.NewWaiting(),
		failures: szsync.NewMap[string, string](),
		ready:    make(chan struct{}),
	}
}

// Registry the spaces of the namespaces this edge serves, and the settings they
// are built from.
type Registry struct {
	// src the settings the spaces are built from: each change of one
	// rebuilds its Space (sync.go)
	src *sources.Sources
	// builder builds spaces, what each namespace runs
	builder *Builder
	spaces  *szsync.Map[string, *Space]
	// cdnCache keeps the responses of the CDN rules
	cdnCache cdncache.Store
	// tenants the ones of spaces; under applyMu
	tenants *tenant.Tenants

	// hosts the namespaces of the hosts the edge serves
	hosts *directory.Hosts
	// owners the resource id holding each namespace
	owners *directory.Claims
	// waiting the settings refused on a namespace or domain still held
	waiting *directory.Waiting
	// failures why the setting of an owner is not loaded, until it is
	failures *szsync.Map[string, string]

	// applyMu orders the changes of the synced maps: a waiting
	// setting is not loaded over a newer one
	applyMu sync.Mutex
	// ready is closed once Sync loaded the settings of the cluster
	ready     chan struct{}
	readyOnce sync.Once
}

// Shutdown stops following the sources, then the cluster.
func (r *Registry) Shutdown(ctx context.Context) error {
	if _shared == nil {
		return nil
	}

	r.src.Close()

	// before the cluster: an Olric cache writes through its node
	if err := r.cdnCache.Close(ctx); err != nil {
		szlog.Warnf("edge: close cdn cache: %v", err)
	}

	return _shared.Shutdown(ctx)
}

// Ready is closed once the settings of the cluster are loaded.
func (r *Registry) Ready() <-chan struct{} {
	if r == nil {
		return nil
	}

	return r.ready
}

// Sources the settings the spaces are built from, by where they come from.
func (r *Registry) Sources() *sources.Sources {
	if r == nil {
		return nil
	}

	return r.src
}

// Cluster the Olric cluster this edge belongs to.
func (r *Registry) Cluster() *cluster.Cluster {
	if r == nil {
		return nil
	}

	return _shared
}

// CDNCache the store of the responses the CDN rules cache.
func (r *Registry) CDNCache() cdncache.Store {
	if r == nil {
		return nil
	}

	return r.cdnCache
}

// Space what namespace ns runs, false when the edge serves none.
func (r *Registry) Space(ns string) (*Space, bool) {
	return r.spaces.Load(ns)
}

// Setting the setting namespace ns runs, szerror.ErrNotFound when the edge
// serves none. It is shared and must not be modified.
func (r *Registry) Setting(ns string) (*edgepb.Setting, error) {
	s, ok := r.Space(ns)
	if !ok {
		return nil, szerror.ErrNotFound
	}

	return s.Setting, nil
}
