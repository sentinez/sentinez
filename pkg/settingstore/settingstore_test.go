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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sentinez/common/sznet/consul"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
)

// fakeKV a Consul in memory.
type fakeKV struct {
	mu      sync.Mutex
	pairs   map[string]consul.Pair
	last    uint64
	err     error
	changed chan struct{}
}

func newFakeKV() *fakeKV {
	return &fakeKV{pairs: make(map[string]consul.Pair), last: 1,
		changed: make(chan struct{})}
}

func (f *fakeKV) ListPairs(ctx context.Context, prefix string, after uint64,
	wait time.Duration) ([]consul.Pair, uint64, error) {
	f.mu.Lock()
	changed, last := f.changed, f.last
	f.mu.Unlock()

	if after >= last {
		select {
		case <-changed:
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, 0, f.err
	}

	var pairs []consul.Pair
	for key, p := range f.pairs {
		p.Key = strings.TrimPrefix(key, prefix)
		pairs = append(pairs, p)
	}

	return pairs, f.last, nil
}

func (f *fakeKV) PutCAS(_ context.Context, key string, raw []byte,
	index uint64) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.pairs[key].Index != index {
		return 0, consul.ErrConflict
	}

	f.last++
	f.pairs[key] = consul.Pair{Value: raw, Index: f.last}
	f.wake()

	return f.last, nil
}

func (f *fakeKV) DeleteCAS(_ context.Context, key string,
	index uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.pairs[key].Index != index {
		return consul.ErrConflict
	}

	f.last++
	delete(f.pairs, key)
	f.wake()

	return nil
}

func (f *fakeKV) wake() {
	close(f.changed)
	f.changed = make(chan struct{})
}

func (f *fakeKV) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.err = err
	f.wake()
}

func managed(id, name string) *edgepb.ManagedSetting {
	return &edgepb.ManagedSetting{
		Setting: &edgepb.Setting{Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Id: id, Name: name},
		}},
		UpdatedBy: "me",
	}
}

// each runs test on both stores.
func each(t *testing.T, test func(t *testing.T, s Store)) {
	t.Helper()

	t.Run("consul", func(t *testing.T) { test(t, newKV(newFakeKV())) })
	t.Run("directory", func(t *testing.T) {
		test(t, newDir(filepath.Join(t.TempDir(), "settings.d")))
	})
}

func TestPut(t *testing.T) {
	each(t, func(t *testing.T, s Store) {
		ctx := t.Context()

		first, err := s.Put(ctx, managed("rsrc_1", "a"), 0)
		require.NoError(t, err)
		require.NotZero(t, first)

		_, err = s.Put(ctx, managed("rsrc_1", "b"), 0)
		require.ErrorIs(t, err, ErrConflict, "it exists")

		second, err := s.Put(ctx, managed("rsrc_1", "c"), first)
		require.NoError(t, err)
		assert.Greater(t, second, first)

		_, err = s.Put(ctx, managed("rsrc_1", "d"), first)
		require.ErrorIs(t, err, ErrConflict, "a stale revision")

		snap, err := s.List(ctx)
		require.NoError(t, err)
		require.Len(t, snap.Settings, 1)
		assert.Equal(t, second, snap.Settings[0].GetRevision())
		assert.Equal(t, "me", snap.Settings[0].GetUpdatedBy())
		assert.Equal(t, "c",
			snap.Settings[0].GetSetting().GetIngress().GetResource().GetName())
	})
}

func TestDelete(t *testing.T) {
	each(t, func(t *testing.T, s Store) {
		ctx := t.Context()
		revision, err := s.Put(ctx, managed("rsrc_1", "a"), 0)
		require.NoError(t, err)

		require.ErrorIs(t, s.Delete(ctx, "rsrc_1", revision+1), ErrConflict)
		require.NoError(t, s.Delete(ctx, "rsrc_1", revision))

		snap, err := s.List(ctx)
		require.NoError(t, err)
		assert.Empty(t, snap.Settings)
	})
}

func TestInvalidIds(t *testing.T) {
	ids := []string{"", "../proxy", "a/b", "a.b", strings.Repeat("a", 129)}

	each(t, func(t *testing.T, s Store) {
		for _, id := range ids {
			_, err := s.Put(t.Context(), managed(id, "a"), 0)
			require.ErrorIs(t, err, errId, id)
			require.ErrorIs(t, s.Delete(t.Context(), id, 0), errId, id)
		}
	})
}

// watcher collects what Watch gives, until the test ends.
func watch(t *testing.T, s Store) func() [][]*edgepb.ManagedSetting {
	t.Helper()

	var (
		mu    sync.Mutex
		calls [][]*edgepb.ManagedSetting
	)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		defer close(done)
		s.Watch(ctx, func(snap Snapshot) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, snap.Settings)
		})
	}()
	t.Cleanup(func() { cancel(); <-done })

	return func() [][]*edgepb.ManagedSetting {
		synctest.Wait()
		mu.Lock()
		defer mu.Unlock()

		return calls
	}
}

func TestWatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.d")
	stores := map[string]func() Store{
		"consul":    func() Store { return newKV(newFakeKV()) },
		"directory": func() Store { return newDir(path) },
	}

	for name, newStore := range stores {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newStore()
				calls := watch(t, s)
				require.Len(t, calls(), 1, "at once")

				_, err := s.Put(t.Context(), managed("rsrc_1", "a"), 0)
				require.NoError(t, err)
				require.Len(t, calls(), 2, "on a change")
				assert.Len(t, calls()[1], 1)

				time.Sleep(_refresh)
				require.Len(t, calls(), 3, "now and then")
			})
		})
	}
}

// TestWatchFailure a Consul that fails is not one without settings.
func TestWatchFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := newFakeKV()
		s := newKV(client)
		_, err := s.Put(t.Context(), managed("rsrc_1", "a"), 0)
		require.NoError(t, err)

		calls := watch(t, s)
		require.Len(t, calls(), 1)

		client.fail(errors.New("connection refused"))
		time.Sleep(2 * _retry)
		require.Len(t, calls(), 1)

		client.fail(nil)
		time.Sleep(_retry)
		require.Len(t, calls(), 2)
		assert.Len(t, calls()[1], 1)
	})
}

func TestPutTooLarge(t *testing.T) {
	_, err := newKV(newFakeKV()).Put(t.Context(),
		managed("rsrc_1", strings.Repeat("a", _maxValue)), 0)

	require.ErrorIs(t, err, errTooLarge)
}

func TestDirIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.d")
	_, err := newDir(path).Put(t.Context(), managed("rsrc_1", "a"), 0)
	require.NoError(t, err)

	entries, err := os.ReadDir(path)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary file left")

	info, err := entries[0].Info()
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestNew(t *testing.T) {
	conf := &settingpb.Config{Flag: &settingpb.Flag{
		ProxyConfig: "/etc/sz/proxy.yaml",
	}}

	s, err := New(conf)
	require.NoError(t, err)
	require.IsType(t, &dir{}, s)
	assert.Equal(t, "/etc/sz/settings.d", s.(*dir).path)

	conf.Env = map[string]string{
		settingpb.Sz_SZ_CONSUL_URI.String(): "http://127.0.0.1:8500",
	}
	s, err = New(conf)
	require.NoError(t, err)
	assert.True(t, s.Shared())
}

// spoil makes the setting id of s one that cannot be read, and returns the
// revision a write over it expects.
func spoil(t *testing.T, s Store, id string) uint64 {
	t.Helper()

	if d, ok := s.(*dir); ok {
		require.NoError(t, os.WriteFile(d.file(id), []byte("a: b: c"),
			0o600))

		return 0
	}

	client, ok := s.(*kv).client.(*fakeKV)
	require.True(t, ok)
	revision, err := client.PutCAS(t.Context(), _prefix+id, []byte{0xff},
		client.pairs[_prefix+id].Index)
	require.NoError(t, err)

	return revision
}

// TestUnreadable a setting that cannot be read holds back none of the others,
// and can be replaced or deleted.
func TestUnreadable(t *testing.T) {
	writes := map[string]func(*testing.T, Store, uint64){
		"delete": func(t *testing.T, s Store, revision uint64) {
			require.NoError(t, s.Delete(t.Context(), "rsrc_bad", revision))
		},
		"replace": func(t *testing.T, s Store, revision uint64) {
			_, err := s.Put(t.Context(), managed("rsrc_bad", "b"), revision)
			require.NoError(t, err)
		},
	}

	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			each(t, func(t *testing.T, s Store) {
				for _, id := range []string{"rsrc_1", "rsrc_bad"} {
					_, err := s.Put(t.Context(), managed(id, "a"), 0)
					require.NoError(t, err)
				}
				revision := spoil(t, s, "rsrc_bad")

				snap, err := s.List(t.Context())
				require.NoError(t, err)
				require.Len(t, snap.Settings, 1)
				require.Len(t, snap.Unreadable, 1)
				assert.Equal(t, "rsrc_bad", snap.Unreadable[0].Id)
				assert.Equal(t, revision, snap.Unreadable[0].Revision)
				require.Error(t, snap.Unreadable[0].Err)

				write(t, s, revision)
				snap, err = s.List(t.Context())
				require.NoError(t, err)
				assert.Empty(t, snap.Unreadable)
			})
		})
	}
}

// TestRevisionNeverGoesBack the setting created after a deletion is not taken
// for the one deleted, by an edge or a client that still has that one.
func TestRevisionNeverGoesBack(t *testing.T) {
	each(t, func(t *testing.T, s Store) {
		ctx := t.Context()
		first, err := s.Put(ctx, managed("rsrc_1", "a"), 0)
		require.NoError(t, err)
		require.NoError(t, s.Delete(ctx, "rsrc_1", first))

		second, err := s.Put(ctx, managed("rsrc_1", "b"), 0)
		require.NoError(t, err)
		assert.Greater(t, second, first)

		_, err = s.Put(ctx, managed("rsrc_1", "c"), first)
		require.ErrorIs(t, err, ErrConflict)
	})
}

// TestDirRefusesWhatItWouldLose a file that does not give the setting back
// is not written: YAML has no field for what this process does not know.
func TestDirRefusesWhatItWouldLose(t *testing.T) {
	d := newDir(filepath.Join(t.TempDir(), "settings.d"))
	m := managed("rsrc_1", "a")
	m.GetSetting().ProtoReflect().SetUnknown(protowire.AppendVarint(
		protowire.AppendTag(nil, 90, protowire.VarintType), 1))

	_, err := d.Put(t.Context(), m, 0)
	require.ErrorIs(t, err, ErrInvalid)

	snap, err := d.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, snap.Settings)
	assert.Empty(t, snap.Unreadable)
}
