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

// Package settingstore keeps the settings szctl manages, one per resource:
// in Consul, for every edge that shares it, or in a directory, for an edge
// without Consul.
package settingstore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/sznet/consul"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

const (
	// _dirName the directory of the settings, beside the proxy.yaml.
	_dirName = "settings.d"
	// _refresh how often Watch gives the settings again unchanged, and
	// _retry how long it waits after a failure.
	_refresh = 30 * time.Second
	_retry   = 5 * time.Second
)

var (
	// ErrConflict the setting changed since the revision given.
	ErrConflict = errors.New("the setting changed since it was read")
	// ErrInvalid the setting cannot be stored: its id, its size.
	ErrInvalid = errors.New("invalid setting")
	errId      = fmt.Errorf("%w: resource id", ErrInvalid)
	// errNotKept the store would give back another setting.
	errNotKept = fmt.Errorf("%w: it does not read back the same", ErrInvalid)
)

// _id the resource ids a setting is stored under: it names a key and a
// file.
var _id = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Unreadable a setting of the store that cannot be read, ex: a file changed
// by hand. It holds back none of the others, and is replaced or deleted as
// any other.
type Unreadable struct {
	Id string
	// Revision the one a write over it expects
	Revision uint64
	Err      error
}

// Snapshot what a Store holds: its settings, with their revision, and those it
// cannot read.
type Snapshot struct {
	Settings   []*edgepb.ManagedSetting
	Unreadable []Unreadable
}

// Of returns the setting of the resource id, nil for none or one that cannot
// be read.
func (s Snapshot) Of(id string) *edgepb.ManagedSetting {
	for _, m := range s.Settings {
		if resourceId(m) == id {
			return m
		}
	}

	return nil
}

// Ids the resource ids s holds a setting of, be it one that cannot be read.
func (s Snapshot) Ids() map[string]struct{} {
	ids := make(map[string]struct{}, len(s.Settings)+len(s.Unreadable))
	for _, m := range s.Settings {
		ids[resourceId(m)] = struct{}{}
	}

	for _, u := range s.Unreadable {
		ids[u.Id] = struct{}{}
	}

	return ids
}

// Revision the one a write of the resource id expects, 0 for none stored.
func (s Snapshot) Revision(id string) uint64 {
	for _, u := range s.Unreadable {
		if u.Id == id {
			return u.Revision
		}
	}

	return s.Of(id).GetRevision()
}

func resourceId(m *edgepb.ManagedSetting) string {
	return m.GetSetting().GetIngress().GetResource().GetId()
}

// Store keeps the settings by resource id. A revision grows with each write
// of a setting, past the ones of a deleted one of the same id; the one of a
// setting that does not exist is 0.
type Store interface {
	// List returns every setting.
	List(ctx context.Context) (Snapshot, error)
	// Put stores m if the revision stored is still expected, and returns
	// the new one; ErrConflict otherwise.
	Put(ctx context.Context, m *edgepb.ManagedSetting,
		expected uint64) (uint64, error)
	// Delete removes the setting of id if the revision stored is still
	// expected; ErrConflict otherwise.
	Delete(ctx context.Context, id string, expected uint64) error
	// Watch calls fn with every setting at once, on each change, and now
	// and then, until ctx ends. What it fails to read it retries: fn
	// never takes a failure for no setting.
	Watch(ctx context.Context, fn WatchFunc)
	// Shared reports whether other edges read the store.
	Shared() bool
}

// WatchFunc takes what List returns.
type WatchFunc func(Snapshot)

// New returns the store of conf: Consul with SZ_CONSUL_URI, else the
// directory settings.d beside the proxy_config flag.
func New(conf *settingpb.Config) (Store, error) {
	uri := conf.Get(settingpb.Sz_SZ_CONSUL_URI)
	if uri == "" {
		path := conf.GetFlag().GetProxyConfig()

		return newDir(filepath.Join(filepath.Dir(path), _dirName)), nil
	}

	client, err := consul.New(uri)
	if err != nil {
		return nil, fmt.Errorf("consul: %w", err)
	}

	return newKV(client), nil
}

// idOf the resource id m is stored under.
func idOf(m *edgepb.ManagedSetting) (string, error) {
	id := m.GetSetting().GetIngress().GetResource().GetId()

	return id, checkId(id)
}

func checkId(id string) error {
	if !_id.MatchString(id) {
		return fmt.Errorf("%w: %q", errId, id)
	}

	return nil
}

// follow calls read, which waits for the next change itself, and gives fn
// what it returns, until ctx ends.
func follow(ctx context.Context, retry time.Duration,
	read func() (Snapshot, error), fn WatchFunc) {
	for ctx.Err() == nil {
		snap, err := read()
		if ctx.Err() != nil {
			return
		}

		if err == nil {
			fn(snap)
			continue
		}

		szlog.Warnf("edge: settings of szctl: %v, those loaded stay", err)
		sleep(ctx, retry)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}
