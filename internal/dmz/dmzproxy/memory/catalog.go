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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrCentral centraldata holds the resource.
	ErrCentral = errors.New("managed by centraldata: change it in the " +
		"console")
	// ErrHeld another resource holds the namespace or the domain.
	ErrHeld = errors.New("held by another resource")
	// ErrQuota its tenant would take more of this edge than it may.
	ErrQuota = space.ErrQuota
	// errInternalDomain the custom domain is one of the namespaces.
	errInternalDomain = errors.New("the domain is under the internal " +
		"domain of the edge")
	errNoNamespace = errors.New("ingress.resource has no namespace nor " +
		"domain")
)

// Entry a setting this edge knows and what it does with it. The setting is
// normalized, and without its certificates.
type Entry struct {
	Managed *edgepb.ManagedSetting
	Source  edgepb.SettingSource
	State   edgepb.SettingState
	// Error why the setting is not loaded, "" when it is
	Error string
}

// Resource the resource of the setting.
func (e *Entry) Resource() *edgepb.Resource {
	return e.Managed.GetSetting().GetIngress().GetResource()
}

// Catalog returns the settings this edge knows, stored being those of the
// store of szctl: by namespace, the one of the higher source first.
func (m *Memory) Catalog(stored []*edgepb.ManagedSetting) []*Entry {
	// no change applies between the settings and their states
	m.applyMu.Lock()
	defer m.applyMu.Unlock()

	var entries []*Entry
	add := func(owner string, source edgepb.SettingSource,
		s *edgepb.Setting) {
		entries = append(entries, m.entry(owner, source,
			&edgepb.ManagedSetting{Setting: s}))
	}

	m.src.central.Range(func(id string, s *edgepb.Setting) bool {
		add(id, _sourceCentral, s)
		return true
	})
	m.src.synced.Range(func(id string, s *edgepb.Setting) bool {
		add(id, _sourceFile, s)
		return true
	})
	m.src.locals.Range(func(_ string, s *edgepb.Setting) bool {
		add("", _sourceFile, s)
		return true
	})
	for _, s := range stored {
		entries = append(entries, m.managedEntry(s))
	}

	slices.SortStableFunc(entries, func(a, b *Entry) int {
		return cmp.Or(
			cmp.Compare(a.Resource().GetNamespace(),
				b.Resource().GetNamespace()),
			cmp.Compare(b.Source, a.Source))
	})

	return entries
}

// managedEntry the entry of s, a setting of the store of szctl: pending
// until this edge received the revision.
func (m *Memory) managedEntry(s *edgepb.ManagedSetting) *Entry {
	id := managedId(s)
	e := m.entry(_ctlOwner+id, _sourceCtl, s)

	cur, _ := m.src.managed.Load(id)
	if cur.GetRevision() < s.GetRevision() {
		e.State = edgepb.SettingState_SETTING_STATE_PENDING
		e.Error = ""
	}

	return e
}

func (m *Memory) entry(owner string, source edgepb.SettingSource,
	s *edgepb.ManagedSetting) *Entry {
	ns := namespace(s.GetSetting())
	e := &Entry{Source: source}
	e.State, e.Error = m.stateOf(owner, ns, source)

	e.Managed = &edgepb.ManagedSetting{
		Setting:   m.shown(ns, e, s.GetSetting()),
		Revision:  s.GetRevision(),
		UpdatedAt: s.GetUpdatedAt(),
		UpdatedBy: s.GetUpdatedBy(),
	}

	return e
}

// shown the setting e gives of raw: the one ns runs when it is loaded, whose
// rules have the ids of their events. One of szctl is stored with its ids and
// always given as stored: what this edge runs may be older than the revision
// of e, and a write made from it would undo the ones between.
func (m *Memory) shown(ns string, e *Entry,
	raw *edgepb.Setting) *edgepb.Setting {
	st := proto.CloneOf(raw)
	if e.Source != _sourceCtl &&
		e.State == edgepb.SettingState_SETTING_STATE_LOADED {
		if running, ok := m.Space(ns); ok {
			st = proto.CloneOf(running.Setting)
		}
	}

	normalize.FillIds(st)
	normalize.NormalizeEdgeSetting(st)
	if st.GetIngress() != nil {
		st.Ingress.Tls = nil
	}

	return st
}

// stateOf what this edge does with the setting of source that owner holds
// ns with, and why it is not loaded.
func (m *Memory) stateOf(owner, ns string, source edgepb.SettingSource,
) (edgepb.SettingState, string) {
	holder, held := m.owners.holder(ns)
	if held && holder != owner && m.sourceOf(holder, ns) > source {
		return edgepb.SettingState_SETTING_STATE_SHADOWED,
			"the namespace is served from " + sourceName(
				m.sourceOf(holder, ns))
	}

	reason, _ := m.failures.Load(owner)
	if m.waiting.of(owner) != nil {
		return edgepb.SettingState_SETTING_STATE_WAITING, reason
	}

	if reason == "" {
		reason = m.refusedReason(owner, source)
	}

	if reason != "" {
		return edgepb.SettingState_SETTING_STATE_REJECTED, reason
	}

	if !held || holder != owner {
		return edgepb.SettingState_SETTING_STATE_PENDING, ""
	}

	return edgepb.SettingState_SETTING_STATE_LOADED, ""
}

// refusedReason why the setting of owner is refused as one of a newer
// version (refusals.go), "" when it is not.
func (m *Memory) refusedReason(owner string,
	source edgepb.SettingSource) string {
	refused := map[edgepb.SettingSource]*refusals{
		_sourceFile:    m.src.syncedRefusals,
		_sourceCtl:     m.src.managedRefusals,
		_sourceCentral: m.src.centralRefusals,
	}[source]

	if _, ok := refused.inForce.Load(ownedId(owner)); !ok {
		return ""
	}

	return "written by a newer version, this edge does not understand it"
}

func sourceName(source edgepb.SettingSource) string {
	switch source {
	case _sourceCentral:
		return "centraldata"
	case _sourceCtl:
		return "szctl"
	default:
		return "proxy.yaml"
	}
}

// Check reports why the setting s, normalized, would not load as the one of
// szctl for its resource, stored being the others of the store: a part of it
// that does not build, a namespace or a domain it cannot have (ErrCentral,
// ErrHeld), a tenant without room for it (ErrQuota). It changes nothing. One
// stored already is not built again.
func (m *Memory) Check(s *edgepb.Setting,
	stored []*edgepb.ManagedSetting) error {
	res := s.GetIngress().GetResource()
	if err := m.checkNames(res); err != nil {
		return err
	}

	for _, e := range m.Catalog(stored) {
		if err := m.conflict(res, e); err != nil {
			return err
		}
	}

	if slices.ContainsFunc(stored, func(e *edgepb.ManagedSetting) bool {
		return proto.Equal(e.GetSetting(), s)
	}) {
		return nil
	}

	m.applyMu.Lock()
	running, _ := m.Space(res.GetNamespace())
	tenant, err := m.tenants.admit(running, s)
	m.applyMu.Unlock()
	if err != nil {
		return err
	}

	draft, err := m.builder.Build(running, tenant, s)
	if err != nil {
		return err
	}

	draft.Release(running)

	return nil
}

// checkNames reports why no resource may have the names of res: neither is
// set, or the domain is one of the namespaces.
func (m *Memory) checkNames(res *edgepb.Resource) error {
	ns, domain := res.GetNamespace(), res.GetDomain()
	if ns == "" {
		return errNoNamespace
	}

	// a setting without a namespace is keyed by its domain: under the
	// internal domain, it only serves a name no namespace holds
	if domain != ns && m.hosts.internal(domain) {
		return fmt.Errorf("%q: %w", domain, errInternalDomain)
	}

	return nil
}

// conflict reports why res cannot be stored beside the setting of e.
func (m *Memory) conflict(res *edgepb.Resource, e *Entry) error {
	other := e.Resource()
	sameId := res.GetId() == other.GetId()
	sameNs := res.GetNamespace() == other.GetNamespace()
	sameDomain := res.GetDomain() != "" &&
		res.GetDomain() == other.GetDomain()

	switch {
	case e.Source == _sourceCentral && (sameId || sameDomain ||
		sameNs && !m.heldBelow(res.GetNamespace())):
		return fmt.Errorf("resource %s: %w", other.GetId(), ErrCentral)
	case e.Source == _sourceCtl && !sameId && sameNs,
		// the one of the file is replaced with its namespace
		sameDomain && !sameNs && (e.Source == _sourceFile || !sameId):
		return fmt.Errorf("%q of %s: %w", other.GetNamespace(),
			other.GetId(), ErrHeld)
	}

	return nil
}

// heldBelow reports whether a setting of szctl or the file holds namespace
// ns: a resource of centraldata only waits for it.
func (m *Memory) heldBelow(ns string) bool {
	holder, held := m.owners.holder(ns)

	return held && m.sourceOf(holder, ns) != _sourceCentral
}

// _seedTimeout bounds what a store that does not answer delays the start.
const _seedTimeout = 5 * time.Second

// Seed loads the settings of the store this edge lacks; see SeedManaged.
func (m *Memory) Seed(ctx context.Context) error {
	if m.src.store == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, _seedTimeout)
	defer cancel()

	settings, err := m.src.store.List(ctx)
	if err != nil {
		return err
	}

	m.SeedManaged(ctx, settings)

	return nil
}
