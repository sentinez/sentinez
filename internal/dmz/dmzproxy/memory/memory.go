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

// Package memory ...
package memory

import (
	"context"
	"sync"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/blocklist"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/certificates"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rooms"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/routes"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/scripts"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secratelimits"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrulesets"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/settings"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/trafficrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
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

	sealer, err := newSealer(conf)
	if err != nil {
		return nil, err
	}

	maxConns, err := upstreamMaxConns(conf)
	if err != nil {
		return nil, err
	}

	guard, err := upstreamGuard(conf)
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

	_store = newMemory(shared, sealer, maxConns, cache,
		conf.Get(settingpb.Sz_SZ_EDGE_DOMAIN))
	_store.proxy.guard, _store.src.store = guard, store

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

// newMemory the store of shared; maxConns bounds the connections to an
// upstream that sets no bound of its own, cache keeps the CDN responses,
// edgeDomain is SZ_EDGE_DOMAIN ("" serves the custom domains only).
func newMemory(shared *cluster.Cluster, sealer *seal.Sealer,
	maxConns int, cache cdncache.Store, edgeDomain string) *Memory {
	owners := newClaims()

	return &Memory{
		src:      newSources(shared),
		ready:    make(chan struct{}),
		failures: szsync.NewMap[string, string](),
		owners:   owners,
		hosts:    newHosts(edgeDomain, owners),
		setting:  settings.New(),
		route:    routes.New(),
		cdnRules: cdnrules.New(),
		cdnCache: cache,
		proxy: proxies{
			rev:         upstream.New(),
			pool:        newProxyPool(),
			maxConns:    maxConns,
			passthrough: szsync.NewMap[string, []string](),
		},
		secRule:   secrules.New(),
		scripts:   scripts.New(),
		limiter:   secratelimits.New(),
		blocklist: blocklist.New(),
		rulesets:  secrulesets.New(),
		rooms:     rooms.New(),
		traffic:   trafficrules.New(),
		waiting:   newWaiting(),
		cert:      certStore{byDomain: certificates.New(), sealer: sealer},
	}
}

type Memory struct {
	src   sources
	proxy proxies
	cert  certStore
	// ready is closed once Sync loaded the settings of the cluster
	ready     chan struct{}
	readyOnce sync.Once
	// failures why the setting of an owner is not loaded, until it is
	failures *szsync.Map[string, string]
	// owners the resource id holding each namespace
	owners *claims
	// waiting the settings refused on a namespace or domain still held
	waiting *waiting
	// applyMu orders the changes of the synced maps: a waiting
	// setting is not loaded over a newer one
	applyMu sync.Mutex
	// hosts the namespaces of the hosts the edge serves
	hosts *hosts
	// cdnCache keeps the responses of the CDN rules
	cdnCache cdncache.Store

	setting  *settings.Setting
	route    *routes.Router
	cdnRules *cdnrules.Rule
	secRule  *secrules.SecRule
	scripts  *scripts.Scripts
	limiter  *secratelimits.Limiter
	// blocklist the clients the limiters and the secrules block in the
	// TLS handshake
	blocklist *blocklist.Blocklist
	rulesets  *secrulesets.Rulesets
	// rooms the waiting rooms of the namespaces
	rooms *rooms.Rooms
	// traffic the traffic rules of the namespaces
	traffic *trafficrules.TrafficRules
}

// sources the settings the stores are built from.
type sources struct {
	// synced holds the settings of every edge of the cluster, by
	// resource id; each change rebuilds the stores (sync.go)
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

// certStore the certificates of the custom domains and the key that
// opens the sealed ones.
type certStore struct {
	byDomain *certificates.Certificates
	// sealer opens the certificates of the settings; nil without
	// SZ_DATA_KEY
	sealer *seal.Sealer
}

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

func (m *Memory) Rulesets() *secrulesets.Rulesets {
	if m == nil {
		return nil
	}

	return m.rulesets
}

func (m *Memory) SecRule() *secrules.SecRule {
	if m == nil {
		return nil
	}

	return m.secRule
}

func (m *Memory) Scripts() *scripts.Scripts {
	if m == nil {
		return nil
	}

	return m.scripts
}

func (m *Memory) Route() *routes.Router {
	if m == nil {
		return nil
	}

	return m.route
}

func (m *Memory) ReverseProxy() *upstream.ReverseProxy {
	if m == nil {
		return nil
	}

	return m.proxy.rev
}

// Cluster the Olric cluster this edge belongs to.
func (m *Memory) Cluster() *cluster.Cluster {
	if m == nil {
		return nil
	}

	return _shared
}

func (m *Memory) Limiter() *secratelimits.Limiter {
	if m == nil {
		return nil
	}

	return m.limiter
}

// Rooms returns the waiting rooms of the namespaces.
func (m *Memory) Rooms() *rooms.Rooms {
	if m == nil {
		return nil
	}

	return m.rooms
}

// TrafficRules returns the traffic rules of the namespaces.
func (m *Memory) TrafficRules() *trafficrules.TrafficRules {
	if m == nil {
		return nil
	}

	return m.traffic
}

func (m *Memory) Setting() *settings.Setting {
	if m == nil {
		return nil
	}

	return m.setting
}

// Certificates the certificates the edge serves, by domain.
func (m *Memory) Certificates() *certificates.Certificates {
	if m == nil {
		return nil
	}

	return m.cert.byDomain
}

// CDNCache the store of the responses the CDN rules cache.
func (m *Memory) CDNCache() cdncache.Store {
	if m == nil {
		return nil
	}

	return m.cdnCache
}

func (m *Memory) CDNRules() *cdnrules.Rule {
	if m == nil {
		return nil
	}

	return m.cdnRules
}
