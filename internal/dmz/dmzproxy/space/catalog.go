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

package space

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/sentinez/common/szdef/normalize"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/sentinez/sentinez/pkg/settingstore"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrCentral centraldata holds the resource.
	ErrCentral = errors.New("managed by centraldata: change it in the " +
		"console")
	// ErrHeld another resource holds the namespace or the domain.
	ErrHeld = errors.New("held by another resource")
	// ErrQuota its tenant would take more of this edge than it may.
	ErrQuota = tenant.ErrQuota
	// errInternalDomain the custom domain is one of the namespaces.
	errInternalDomain = errors.New("the domain is under the internal " +
		"domain of the edge")
	errNoNamespace = errors.New("ingress.resource has no namespace nor " +
		"domain")
)

// _newerVersion why a setting this edge does not understand is not loaded.
const _newerVersion = "written by a newer version, this edge does not " +
	"understand it"

// _deleting why a setting the store lacks is still there.
const _deleting = "deleted, this edge has not applied it yet"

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
// store of szctl and unreadable those it cannot read: by namespace, the one
// of the higher source first. One deleted from the store is pending, at
// revision 0, until this edge drops it: it may still serve it.
func (r *Registry) Catalog(stored []*edgepb.ManagedSetting,
	unreadable ...settingstore.Unreadable) []*Entry {
	// no change applies between the settings and their states
	r.applyMu.Lock()
	defer r.applyMu.Unlock()

	entries := r.entries(stored)
	for _, u := range unreadable {
		entries = append(entries, r.unreadableEntry(u))
	}

	return sortEntries(append(entries, r.deleted(stored, unreadable)...))
}

// entries those of stored, of centraldata and of the files.
func (r *Registry) entries(stored []*edgepb.ManagedSetting) []*Entry {
	var entries []*Entry
	r.src.Each(func(owner string, source edgepb.SettingSource,
		s *edgepb.Setting) {
		entries = append(entries, r.entry(owner, source,
			&edgepb.ManagedSetting{Setting: s}))
	})
	for _, s := range stored {
		entries = append(entries, r.managedEntry(s))
	}

	return entries
}

// sortEntries sorts entries by namespace, the higher source first.
func sortEntries(entries []*Entry) []*Entry {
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
func (r *Registry) managedEntry(s *edgepb.ManagedSetting) *Entry {
	id := sources.ManagedId(s)
	e := r.entry(sources.CtlOwner(id), sources.Ctl, s)

	cur, _ := r.src.Managed.Load(id)
	if cur.GetRevision() < s.GetRevision() {
		e.State = edgepb.SettingState_SETTING_STATE_PENDING
		e.Error = ""
	}

	return e
}

// unreadableEntry the entry of u: the setting this edge has of it, if any,
// which it keeps.
func (r *Registry) unreadableEntry(u settingstore.Unreadable) *Entry {
	held, _ := r.src.Managed.Load(u.Id)
	s := held.GetSetting()
	if s == nil {
		s = &edgepb.Setting{Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Id: u.Id},
		}}
	}

	e := r.entry(sources.CtlOwner(u.Id), sources.Ctl,
		&edgepb.ManagedSetting{Setting: s, Revision: u.Revision})
	e.State = edgepb.SettingState_SETTING_STATE_REJECTED
	e.Error = "the store cannot read it: " + u.Err.Error()

	return e
}

// deleted the entries of the settings of szctl this edge still has, and the
// store no longer does.
func (r *Registry) deleted(stored []*edgepb.ManagedSetting,
	unreadable []settingstore.Unreadable) []*Entry {
	live := make(map[string]struct{}, len(stored)+len(unreadable))
	for _, s := range stored {
		live[sources.ManagedId(s)] = struct{}{}
	}
	for _, u := range unreadable {
		live[u.Id] = struct{}{}
	}

	var entries []*Entry
	r.src.Managed.Range(func(id string, m *edgepb.ManagedSetting) bool {
		if _, ok := live[id]; ok {
			return true
		}

		e := r.entry(sources.CtlOwner(id), sources.Ctl, m)
		// a write expects none
		e.Managed.Revision = 0
		e.State = edgepb.SettingState_SETTING_STATE_PENDING
		e.Error = _deleting
		entries = append(entries, e)

		return true
	})

	return entries
}

func (r *Registry) entry(owner string, source edgepb.SettingSource,
	s *edgepb.ManagedSetting) *Entry {
	ns := sources.Namespace(s.GetSetting())
	e := &Entry{Source: source}
	e.State, e.Error = r.stateOf(owner, ns, source)

	e.Managed = &edgepb.ManagedSetting{
		Setting:   r.shown(ns, e, s.GetSetting()),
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
func (r *Registry) shown(ns string, e *Entry,
	raw *edgepb.Setting) *edgepb.Setting {
	st := proto.CloneOf(raw)
	if e.Source != sources.Ctl &&
		e.State == edgepb.SettingState_SETTING_STATE_LOADED {
		if running, ok := r.Space(ns); ok {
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
func (r *Registry) stateOf(owner, ns string, source edgepb.SettingSource,
) (edgepb.SettingState, string) {
	holder, held := r.owners.Holder(ns)
	if held && holder != owner && r.src.Of(holder, ns) > source {
		return edgepb.SettingState_SETTING_STATE_SHADOWED,
			"the namespace is served from " + sources.Name(
				r.src.Of(holder, ns))
	}

	reason := r.unserved.Reason(owner)
	if r.unserved.Waiting(owner) != nil {
		return edgepb.SettingState_SETTING_STATE_WAITING, reason
	}

	if reason == "" && r.src.Refused(owner, source) {
		reason = _newerVersion
	}

	if reason != "" {
		return edgepb.SettingState_SETTING_STATE_REJECTED, reason
	}

	if !held || holder != owner {
		return edgepb.SettingState_SETTING_STATE_PENDING, ""
	}

	return edgepb.SettingState_SETTING_STATE_LOADED, ""
}

// Check reports why the setting s, normalized, would not load as the one of
// szctl for its resource, stored being the others of the store: a part of it
// that does not build, a namespace or a domain it cannot have (ErrCentral,
// ErrHeld), a tenant without room for it (ErrQuota). It changes nothing. One
// stored already is not built again.
func (r *Registry) Check(s *edgepb.Setting,
	stored []*edgepb.ManagedSetting) error {
	res := s.GetIngress().GetResource()
	if err := r.checkNames(res); err != nil {
		return err
	}

	if err := r.checkConflicts(res, stored); err != nil {
		return err
	}

	if slices.ContainsFunc(stored, func(e *edgepb.ManagedSetting) bool {
		return proto.Equal(e.GetSetting(), s)
	}) {
		return nil
	}

	r.applyMu.Lock()
	running, _ := r.Space(res.GetNamespace())
	owner, err := r.tenants.Admit(running.setting(), s)
	r.applyMu.Unlock()
	if err != nil {
		return err
	}

	draft, err := r.builder.Build(running, owner, s)
	if err != nil {
		return err
	}

	draft.Release(running)

	return nil
}

// checkNames reports why no resource may have the names of res: neither is
// set, or the domain is one of the namespaces.
func (r *Registry) checkNames(res *edgepb.Resource) error {
	ns, domain := res.GetNamespace(), res.GetDomain()
	if ns == "" {
		return errNoNamespace
	}

	// a setting without a namespace is keyed by its domain: under the
	// internal domain, it only serves a name no namespace holds
	if domain != ns && r.hosts.Internal(domain) {
		return fmt.Errorf("%q: %w", domain, errInternalDomain)
	}

	return nil
}

// checkConflicts reports why res cannot be stored beside the settings of
// stored, of centraldata and of the files.
func (r *Registry) checkConflicts(res *edgepb.Resource,
	stored []*edgepb.ManagedSetting) error {
	r.applyMu.Lock()
	entries := sortEntries(r.entries(stored))
	r.applyMu.Unlock()

	for _, e := range entries {
		if err := r.conflict(res, e); err != nil {
			return err
		}
	}

	return nil
}

// conflict reports why res cannot be stored beside the setting of e.
func (r *Registry) conflict(res *edgepb.Resource, e *Entry) error {
	other := e.Resource()
	sameId := res.GetId() == other.GetId()
	sameNs := res.GetNamespace() == other.GetNamespace()
	sameDomain := res.GetDomain() != "" &&
		res.GetDomain() == other.GetDomain()

	switch {
	case e.Source == sources.Central && (sameId || sameDomain ||
		sameNs && !r.heldBelow(res.GetNamespace())):
		return fmt.Errorf("resource %s: %w", other.GetId(), ErrCentral)
	case e.Source == sources.Ctl && !sameId && sameNs,
		// the one of the file is replaced with its namespace
		sameDomain && !sameNs && (e.Source == sources.File || !sameId):
		return fmt.Errorf("%q of %s: %w", other.GetNamespace(),
			other.GetId(), ErrHeld)
	}

	return nil
}

// heldBelow reports whether a setting of szctl or the file holds namespace
// ns: a resource of centraldata only waits for it.
func (r *Registry) heldBelow(ns string) bool {
	holder, held := r.owners.Holder(ns)

	return held && r.src.Of(holder, ns) != sources.Central
}
