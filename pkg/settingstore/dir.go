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

package settingstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/protobuf/proto"
)

const _ext = ".yaml"

var _ Store = (*dir)(nil)

// dir keeps each setting in a YAML file, <resource id>.yaml, whose setting
// block is the one of a proxy.yaml. One process writes it.
type dir struct {
	path    string
	refresh time.Duration
	retry   time.Duration

	mu sync.Mutex
	// last the revision given last
	last uint64
	// changed is closed at the next write, and replaced
	changed chan struct{}
}

func newDir(path string) *dir {
	return &dir{
		path: path, refresh: _refresh, retry: _retry,
		changed: make(chan struct{}),
	}
}

func (*dir) Shared() bool { return false }

func (d *dir) List(context.Context) ([]*edgepb.ManagedSetting,
	[]Unreadable, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.list()
}

func (d *dir) list() ([]*edgepb.ManagedSetting, []Unreadable, error) {
	entries, err := os.ReadDir(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	var (
		settings   []*edgepb.ManagedSetting
		unreadable []Unreadable
	)
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), _ext)
		if !ok || checkId(id) != nil {
			continue
		}

		m, err := d.read(id)
		if err != nil {
			unreadable = append(unreadable, Unreadable{Id: id, Err: err})
			continue
		}

		settings = append(settings, m)
	}

	return settings, unreadable, nil
}

func (d *dir) file(id string) string {
	return filepath.Join(d.path, id+_ext)
}

// read the setting of id; an empty one when there is none.
func (d *dir) read(id string) (*edgepb.ManagedSetting, error) {
	m := &edgepb.ManagedSetting{}

	data, err := os.ReadFile(d.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}

	if err := proxyconfig.UnmarshalMessage(data, m); err != nil {
		return nil, fmt.Errorf("%s: %w", d.file(id), err)
	}

	if held, _ := idOf(m); held != id {
		return nil, fmt.Errorf("%s holds the setting of %q", d.file(id),
			held)
	}

	return m, nil
}

func (d *dir) Put(_ context.Context, m *edgepb.ManagedSetting,
	expected uint64) (uint64, error) {
	id, err := idOf(m)
	if err != nil {
		return 0, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.check(id, expected); err != nil {
		return 0, err
	}

	stored := &edgepb.ManagedSetting{
		Setting: m.GetSetting(), Revision: d.next(expected),
		UpdatedAt: m.GetUpdatedAt(), UpdatedBy: m.GetUpdatedBy(),
	}

	data, err := encode(stored)
	if err != nil {
		return 0, err
	}

	if err := d.write(id, data); err != nil {
		return 0, err
	}
	d.notify()

	return stored.GetRevision(), nil
}

// next the revision of a write over current. It is the time in milliseconds,
// so that the one of a setting deleted then created again is past the ones an
// edge, or a client, may still have; and it grows even if the clock does not.
func (d *dir) next(current uint64) uint64 {
	now := uint64(max(time.Now().UnixMilli(), 0))
	d.last = max(now, d.last+1, current+1)

	return d.last
}

// encode m for its file, once it reads back from it: a file that does not
// would be lost to the edge.
func encode(m *edgepb.ManagedSetting) ([]byte, error) {
	data, err := proxyconfig.MarshalMessage(m)
	if err != nil {
		return nil, err
	}

	back := &edgepb.ManagedSetting{}
	if err := proxyconfig.UnmarshalMessage(data, back); err != nil {
		return nil, fmt.Errorf("%w: %v", errNotKept, err)
	}

	if !proto.Equal(back, m) {
		return nil, errNotKept
	}

	return data, nil
}

// check fails unless expected is the revision stored of id: 0 for one that
// cannot be read, as for none.
func (d *dir) check(id string, expected uint64) error {
	cur, _ := d.read(id)
	if cur.GetRevision() != expected {
		return ErrConflict
	}

	return nil
}

// write data to the file of id, which holds the former one or data, never
// a part of it.
func (d *dir) write(id string, data []byte) error {
	// the headers sent to an upstream may hold a secret
	if err := os.MkdirAll(d.path, 0o700); err != nil {
		return err
	}

	// created 0600
	tmp, err := os.CreateTemp(d.path, id+".tmp-*")
	if err != nil {
		return err
	}
	// fails once renamed
	defer func() { _ = os.Remove(tmp.Name()) }()

	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), d.file(id))
}

func (d *dir) Delete(_ context.Context, id string, expected uint64) error {
	if err := checkId(id); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.check(id, expected); err != nil {
		return err
	}

	err := os.Remove(d.file(id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	d.notify()

	return nil
}

func (d *dir) notify() {
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *dir) Watch(ctx context.Context, fn WatchFunc) {
	// closed: the first read waits for nothing
	next := make(chan struct{})
	close(next)

	follow(ctx, d.retry, func() ([]*edgepb.ManagedSetting, []Unreadable,
		error) {
		d.wait(ctx, next)

		d.mu.Lock()
		defer d.mu.Unlock()
		next = d.changed

		return d.list()
	}, fn)
}

// wait for next to close, for the refresh at most.
func (d *dir) wait(ctx context.Context, next <-chan struct{}) {
	timer := time.NewTimer(d.refresh)
	defer timer.Stop()

	select {
	case <-next:
	case <-timer.C:
	case <-ctx.Done():
	}
}
