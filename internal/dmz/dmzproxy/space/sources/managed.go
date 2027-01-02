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

package sources

import (
	"context"
	"time"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

const (
	// _managedMap names the synced map of the settings of szctl, by
	// resource id: only the leader of the zone follows their store and
	// writes it (ReplaceManaged), every edge loads it.
	_managedMap = "sentinez.dmz.edge.managed"
	// _ctlOwner prefixes the resource id a setting of szctl holds its
	// namespace as: centraldata holds the ones of the same resource by
	// the id alone, and neither may unload the other.
	_ctlOwner = "ctl:"
	// _seedTimeout bounds what a store that does not answer delays the
	// start.
	_seedTimeout = 5 * time.Second
)

// ManagedMap the settings of szctl on every edge of the cluster, by resource
// id.
type ManagedMap = cluster.SyncMap[edgepb.ManagedSetting,
	*edgepb.ManagedSetting]

// Store the store of the settings of szctl, nil without one.
func (s *Sources) Store() settingstore.Store { return s.store }

// seed loads the settings of the store this edge lacks; see SeedManaged.
func (s *Sources) seed(ctx context.Context) error {
	if s.store == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, _seedTimeout)
	defer cancel()

	settings, unreadable, err := s.store.List(ctx)
	if err != nil {
		return err
	}
	logUnreadable(unreadable)

	s.SeedManaged(ctx, settings)

	return nil
}

// ReplaceManaged makes settings, all those of the store but unreadable, the
// ones of the cluster, until ctx ends. What the cluster has of an unreadable
// one stays. Called again unchanged, it puts back what a
// deposed leader wrote since: the map keeps the last write.
func (s *Sources) ReplaceManaged(ctx context.Context,
	settings []*edgepb.ManagedSetting,
	unreadable ...settingstore.Unreadable) {
	ctx, cancel := context.WithTimeout(ctx, WriteTimeout)
	defer cancel()

	logUnreadable(unreadable)

	live := make(map[string]struct{}, len(settings)+len(unreadable))
	for _, u := range unreadable {
		live[u.Id] = struct{}{}
	}
	for _, st := range settings {
		live[ManagedId(st)] = struct{}{}
		s.storeManaged(ctx, st)
	}

	s.removeManaged(ctx, live)
}

// removeManaged removes the settings of the cluster that are not of live.
func (s *Sources) removeManaged(ctx context.Context,
	live map[string]struct{}) {
	var gone []string
	s.Managed.Range(func(id string, _ *edgepb.ManagedSetting) bool {
		if _, ok := live[id]; !ok {
			gone = append(gone, id)
		}

		return true
	})

	for _, id := range gone {
		if ctx.Err() != nil {
			return
		}

		if err := s.Managed.Delete(ctx, id); err != nil {
			szlog.Warnf("edge: setting of szctl %s: %v", id, err)
		}
	}
}

func logUnreadable(unreadable []settingstore.Unreadable) {
	for _, u := range unreadable {
		szlog.Errorf("edge: setting of szctl %s cannot be read, the one "+
			"loaded, if any, stays: %v", u.Id, u.Err)
	}
}

// SeedManaged loads the settings the cluster lacks, or holds older, on an
// edge that starts: it does not serve the ones of proxy.yaml in their place
// until the zone has a leader.
func (s *Sources) SeedManaged(ctx context.Context,
	settings []*edgepb.ManagedSetting) {
	for _, st := range settings {
		cur, _ := s.Managed.Load(ManagedId(st))
		if cur.GetRevision() < st.GetRevision() {
			s.storeManaged(ctx, st)
		}
	}
}

func (s *Sources) storeManaged(ctx context.Context,
	st *edgepb.ManagedSetting) {
	if ctx.Err() != nil {
		return
	}

	if err := s.Managed.Store(ctx, ManagedId(st), st); err != nil {
		szlog.Warnf("edge: setting of szctl %s: %v", ManagedId(st), err)
	}
}

// ManagedId the resource id of st, which Managed holds it by.
func ManagedId(st *edgepb.ManagedSetting) string {
	return st.GetSetting().GetIngress().GetResource().GetId()
}

// CtlOwner who the setting of szctl for resource id holds its namespace as.
func CtlOwner(id string) string {
	return _ctlOwner + id
}

// managedSetting the setting of szctl that holds namespace ns, and its
// owner; nil for none.
func (s *Sources) managedSetting(ns string) (string, *edgepb.Setting) {
	var (
		holder string
		held   *edgepb.Setting
	)
	s.Managed.Range(func(id string, m *edgepb.ManagedSetting) bool {
		st := s.managedRefusals.current(id, m.GetSetting())
		if st == nil || Namespace(st) != ns {
			return true
		}

		holder, held = CtlOwner(id), st

		return false
	})

	return holder, held
}
