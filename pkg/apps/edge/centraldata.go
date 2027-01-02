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

package edge

import (
	"context"
	"errors"
	"io"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsecurity/sign"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szgrpc/client/discovery"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/central"
	"github.com/sentinez/sentinez/internal/dmz/dmzsync"
	"github.com/sentinez/sentinez/pkg/cluster/leader"
)

// errCentralConfig the edge holds a service token but cannot use it.
var errCentralConfig = errors.New("centraldata sync is not configured")

// Lead campaigns for the leadership of the zone until ctx ends. The leader
// keeps the zone Status in Consul, follows the settings of szctl and, when
// the edge holds a service token
// (SZ_SERVICE_TOKEN), follows centraldata for the whole cluster: it
// writes the settings of the tables to the synced map every edge loads.
func (s *SentinezEdgeServer) Lead(ctx context.Context) error {
	if !s.beginLead() {
		return nil
	}
	defer s.leading.Done()

	tasks := []leader.Task{s.elector.PublishStatus(), s.followStore}
	if s.conf.Get(settingpb.Sz_SZ_SERVICE_TOKEN) != "" {
		tasks = append(tasks, s.followCentralData)
	}

	return s.elector.Run(ctx, leader.All(tasks...))
}

// beginLead counts a running Lead, unless the server is shutting down.
func (s *SentinezEdgeServer) beginLead() bool {
	s.leadMu.Lock()
	defer s.leadMu.Unlock()

	if s.leadClosed {
		return false
	}

	s.leading.Add(1)

	return true
}

// endLead stops new Leads and waits for the running one, so nothing
// writes the cluster once it stops.
func (s *SentinezEdgeServer) endLead() {
	s.leadMu.Lock()
	s.leadClosed = true
	s.leadMu.Unlock()

	s.leading.Wait()
}

// waitSynced waits for the store to sync with the cluster, as the maps are
// written after that only: false when ctx ended first.
func (s *SentinezEdgeServer) waitSynced(ctx context.Context) bool {
	select {
	case <-s.proxy.Memory().Ready():
		return true
	case <-ctx.Done():
		return false
	}
}

// followStore is the leader.Task that writes the settings of szctl to the
// synced map every edge loads, as their store changes, until the term ends.
func (s *SentinezEdgeServer) followStore(ctx context.Context,
	_ leader.Term) error {
	if !s.waitSynced(ctx) {
		return nil
	}

	src := s.proxy.Memory().Sources()
	src.Store().Watch(ctx, func(all []*edgepb.ManagedSetting) {
		src.ReplaceManaged(ctx, all)
	})

	return nil
}

// followCentralData is the leader.Task that loads the tables of centraldata
// and keeps them current, until the term ends. It never ends the term: a
// configuration error does not mend by campaigning again, and the settings
// already in the cluster serve meanwhile.
func (s *SentinezEdgeServer) followCentralData(ctx context.Context,
	term leader.Term) error {
	if !s.waitSynced(ctx) {
		return nil
	}

	follower, err := s.newFollower(ctx)
	if err != nil {
		szlog.Errorf("edge: centraldata: %v", err)

		return nil
	}
	defer follower.Close()

	szlog.Infof("edge: centraldata: followed by %s, term %d",
		term.Node, term.Index)

	// Start returns once the tables are loaded, or when the term ends; the
	// follower logs its retries meanwhile
	if err := follower.Start(ctx); err == nil {
		<-ctx.Done()
	}

	return nil
}

// newFollower the follower of the term of ctx.
func (s *SentinezEdgeServer) newFollower(ctx context.Context,
) (*dmzsync.Follower, error) {
	key, err := sign.ParseKey(s.conf.Get(settingpb.Sz_SZ_SYNC_KEY))
	if err != nil {
		return nil, errors.Join(errCentralConfig, err)
	}

	cluster := s.proxy.Memory().Cluster()
	if cluster == nil {
		return nil, errors.Join(errCentralConfig, errors.New("no cluster"))
	}

	source := dmzsync.NewSource(cluster, s.dialCentralData)

	sink := central.NewSink(ctx, s.proxy.Memory().Sources())

	return dmzsync.New(source, sink, key, 0), nil
}

// dialCentralData finds centraldata in consul and connects to it with the
// internal mTLS and the service token of the edge.
func (s *SentinezEdgeServer) dialCentralData(context.Context,
) (centraldatapb.CentralDataServiceClient, io.Closer, error) {
	tls := connection.TLSFromConfig(s.conf)
	consul := discovery.WithConsulURL(
		s.conf.Get(settingpb.Sz_SZ_CONSUL_URI))

	cl, conn, err := clients.NewCentralData(tls,
		s.conf.Get(settingpb.Sz_SZ_SERVICE_TOKEN), consul)
	if err != nil {
		return nil, nil, err
	}

	return cl, conn, nil
}
