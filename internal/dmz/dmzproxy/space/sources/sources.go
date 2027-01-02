// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package sources keeps the settings the edge builds its spaces from, by where
// they come from: the proxy.yaml of an edge, szctl and the tables of
// centraldata. A namespace is served from the highest of them that has it, in
// this order; what each change does to the spaces is up to the Hooks.
package sources

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/sentinez/sentinez/pkg/settingstore"
)

const (
	// _settingsMap names the synced map of the edge settings.
	_settingsMap = "sentinez.dmz.edge.settings"
	// _centralMap names the synced map of the settings built from the
	// tables of centraldata, by resource id: only the leader of the zone
	// follows centraldata and writes it (central.Sink), every edge loads it.
	_centralMap = "sentinez.dmz.edge.central"
)

// The sources, the highest last.
const (
	File    = edgepb.SettingSource_SETTING_SOURCE_FILE
	Ctl     = edgepb.SettingSource_SETTING_SOURCE_CTL
	Central = edgepb.SettingSource_SETTING_SOURCE_CENTRALDATA
)

// WriteTimeout bounds the writes of one change of a source to the cluster:
// past it the rest apply here only, and the reconcile of the map shares
// them.
const WriteTimeout = 30 * time.Second

// SettingMap the settings of a source on every edge of the cluster, by id.
type SettingMap = cluster.SyncMap[edgepb.Setting, *edgepb.Setting]

// ApplyFunc applies the change of the setting id of a source: prev is nil for
// a new one, next for a removed one.
type ApplyFunc func(id string, prev, next *edgepb.Setting)

// Hooks what a change of each source does.
type Hooks struct {
	File    ApplyFunc
	Ctl     ApplyFunc
	Central ApplyFunc
}

// Sources the settings the spaces are built from.
type Sources struct {
	// Synced holds the settings of the files of every edge of the cluster,
	// by tenant id
	Synced *SettingMap
	// Central holds the settings built from centraldata, by resource id;
	// the leader writes it through central.Sink
	Central *SettingMap
	// Managed holds the settings of szctl, by resource id; the leader
	// writes it from the store (ReplaceManaged)
	Managed *ManagedMap
	// locals the settings of this edge's file that are not synced, by
	// namespace: loaded back when a higher source releases the namespace
	locals *szsync.Map[string, *edgepb.Setting]

	// store the one of the settings of szctl, nil without one
	store settingstore.Store

	// syncedRefusals, centralRefusals and managedRefusals the settings of
	// Synced, Central and Managed this edge does not understand
	// (refusals.go)
	syncedRefusals  *refusals
	centralRefusals *refusals
	managedRefusals *refusals
}

// New the sources shared through c, the settings of szctl being those of
// store; nil for none.
func New(c *cluster.Cluster, store settingstore.Store) *Sources {
	return &Sources{
		Synced:  cluster.NewSyncMap[edgepb.Setting](c, _settingsMap),
		Central: cluster.NewSyncMap[edgepb.Setting](c, _centralMap),
		Managed: cluster.NewSyncMap[edgepb.ManagedSetting](c, _managedMap),
		locals:  szsync.NewMap[string, *edgepb.Setting](),
		store:   store,

		syncedRefusals:  newRefusals("synced"),
		centralRefusals: newRefusals("centraldata"),
		managedRefusals: newRefusals("szctl"),
	}
}

// Watch calls hooks on each change of the synced maps, but for the settings
// this edge does not understand.
func (s *Sources) Watch(hooks Hooks) {
	s.Synced.OnChange(s.syncedRefusals.gate(hooks.File))
	s.Central.OnChange(s.centralRefusals.gate(hooks.Central))

	apply := s.managedRefusals.gate(hooks.Ctl)
	s.Managed.OnChange(func(id string, prev, next *edgepb.ManagedSetting) {
		apply(id, prev.GetSetting(), next.GetSetting())
	})
}

// Start loads the settings of the cluster, then those of szctl it lacks.
func (s *Sources) Start(ctx context.Context) error {
	if err := s.Synced.Start(ctx); err != nil {
		return err
	}

	if err := s.Central.Start(ctx); err != nil {
		return fmt.Errorf("centraldata: %w", err)
	}

	if err := s.Managed.Start(ctx); err != nil {
		return fmt.Errorf("szctl: %w", err)
	}

	// Consul down does not stop the edge: the leader loads them later
	if err := s.seed(ctx); err != nil {
		szlog.Warnf("edge: settings of szctl: %v", err)
	}

	return nil
}

// Close stops following the synced maps.
func (s *Sources) Close() {
	if err := s.Synced.Close(); err != nil {
		szlog.Warnf("edge: close settings sync: %v", err)
	}

	if err := s.Central.Close(); err != nil {
		szlog.Warnf("edge: close centraldata sync: %v", err)
	}

	if err := s.Managed.Close(); err != nil {
		szlog.Warnf("edge: close szctl settings sync: %v", err)
	}
}

// KeepLocal keeps st, a setting of this edge's file that is not synced.
func (s *Sources) KeepLocal(st *edgepb.Setting) {
	s.locals.Store(Namespace(st), st)
}

// Each calls fn with every setting of centraldata and of the files, as
// received, and its owner. Those of szctl are read from its store: this edge
// may not have the last ones yet.
func (s *Sources) Each(fn func(owner string, source edgepb.SettingSource,
	st *edgepb.Setting)) {
	each := func(source edgepb.SettingSource,
	) func(string, *edgepb.Setting) bool {
		return func(owner string, st *edgepb.Setting) bool {
			fn(owner, source, st)
			return true
		}
	}

	s.Central.Range(each(Central))
	s.Synced.Range(each(File))
	s.locals.Range(func(_ string, st *edgepb.Setting) bool {
		return each(File)("", st)
	})
}

// Lower the setting under the one of centraldata for namespace ns, and its
// owner: the one of szctl, else of the file; nil for none.
func (s *Sources) Lower(ns string) (string, *edgepb.Setting) {
	if owner, st := s.managedSetting(ns); st != nil {
		return owner, st
	}

	return s.fileSetting(ns)
}

// Lowers what Lower gives for every namespace that has one, read once.
func (s *Sources) Lowers() map[string]*edgepb.Setting {
	lowers := make(map[string]*edgepb.Setting)

	// the higher last
	s.Synced.Range(func(id string, st *edgepb.Setting) bool {
		if st = s.syncedRefusals.current(id, st); st != nil {
			lowers[Namespace(st)] = st
		}

		return true
	})
	s.locals.Range(func(ns string, st *edgepb.Setting) bool {
		lowers[ns] = st
		return true
	})
	s.Managed.Range(func(id string, m *edgepb.ManagedSetting) bool {
		st := s.managedRefusals.current(id, m.GetSetting())
		if st != nil {
			lowers[Namespace(st)] = st
		}

		return true
	})

	return lowers
}

// fileSetting the setting of the file that holds namespace ns and its id:
// this edge's own, whose id is "", or a synced one; nil for none.
func (s *Sources) fileSetting(ns string) (string, *edgepb.Setting) {
	if st, ok := s.locals.Load(ns); ok {
		return "", st
	}

	var (
		holder string
		held   *edgepb.Setting
	)
	s.Synced.Range(func(id string, st *edgepb.Setting) bool {
		st = s.syncedRefusals.current(id, st)
		if st == nil || Namespace(st) != ns {
			return true
		}

		holder, held = id, st

		return false
	})

	return holder, held
}

// CentralSetting the setting in force of centraldata for resource id.
func (s *Sources) CentralSetting(id string) *edgepb.Setting {
	st, _ := s.Central.Load(id)

	return s.centralRefusals.current(id, st)
}

// Of the source of the setting owner holds namespace ns with.
func (s *Sources) Of(owner, ns string) edgepb.SettingSource {
	if strings.HasPrefix(owner, _ctlOwner) {
		return Ctl
	}

	// a tenant id names a setting of the file
	if st := s.CentralSetting(owner); st != nil && Namespace(st) == ns {
		return Central
	}

	return File
}

// Refused reports whether the last setting of owner from source is refused as
// one of a newer version (refusals.go).
func (s *Sources) Refused(owner string, source edgepb.SettingSource) bool {
	id := strings.TrimPrefix(owner, _ctlOwner)
	_, ok := s.refusalsOf(source).inForce.Load(id)

	return ok
}

func (s *Sources) refusalsOf(source edgepb.SettingSource) *refusals {
	switch source {
	case Central:
		return s.centralRefusals
	case Ctl:
		return s.managedRefusals
	default:
		return s.syncedRefusals
	}
}

// ForeignLower reports whether the namespace ns of st, a setting of
// centraldata, is the one of a lower setting of another tenant.
func (s *Sources) ForeignLower(ns string, st *edgepb.Setting) bool {
	_, lower := s.Lower(ns)

	return Foreign(st.GetMetadata().GetTenantId(), lower)
}

// Foreign reports whether lower, a setting of szctl or the file, is of
// another tenant than tenantId, the one of a resource of centraldata: that
// resource gets neither its namespace nor what it holds. The database does
// not know the namespaces of these settings, so it cannot refuse them. A
// setting without a tenant of its own belongs to none.
func Foreign(tenantId string, lower *edgepb.Setting) bool {
	held := lower.GetMetadata().GetTenantId()

	return defaults.IsOwnTenant(held) && held != tenantId
}

// Namespace of the raw (not normalized) st, as
// normalize.NormalizeEdgeSetting normalizes it.
func Namespace(st *edgepb.Setting) string {
	return normalize.ResourceNamespace(st.GetIngress().GetResource())
}

// Name of source, for the logs and the operators.
func Name(source edgepb.SettingSource) string {
	switch source {
	case Central:
		return "centraldata"
	case Ctl:
		return "szctl"
	default:
		return "proxy.yaml"
	}
}
