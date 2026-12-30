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
	"time"

	"github.com/sentinez/common/sznet/consul"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/protobuf/proto"
)

const (
	// _prefix the keys of the settings, by resource id.
	_prefix = "sentinez/dmz/edge/settings/"
	// _maxValue the most bytes Consul stores under a key.
	_maxValue = 512 << 10
)

var errTooLarge = fmt.Errorf("%w: too large", ErrInvalid)

// kvClient the part of consul.Client the store uses.
type kvClient interface {
	ListPairs(ctx context.Context, prefix string, after uint64,
		wait time.Duration) ([]consul.Pair, uint64, error)
	PutCAS(ctx context.Context, key string, raw []byte,
		index uint64) (uint64, error)
	DeleteCAS(ctx context.Context, key string, index uint64) error
}

var _ Store = (*kv)(nil)

// kv keeps the settings in Consul, each encoded in binary: what an older
// edge does not know of a setting stays in it, and it refuses the setting
// instead of loading it without. The revision is the ModifyIndex.
type kv struct {
	client  kvClient
	refresh time.Duration
	retry   time.Duration
}

func newKV(client kvClient) *kv {
	return &kv{client: client, refresh: _refresh, retry: _retry}
}

func (*kv) Shared() bool { return true }

func (s *kv) List(ctx context.Context) ([]*edgepb.ManagedSetting, error) {
	settings, _, err := s.list(ctx, 0)

	return settings, err
}

// list the settings and the index of the answer, waiting for a change past
// after when it is not 0.
func (s *kv) list(ctx context.Context, after uint64,
) ([]*edgepb.ManagedSetting, uint64, error) {
	pairs, index, err := s.client.ListPairs(ctx, _prefix, after, s.refresh)
	if err != nil {
		return nil, 0, err
	}

	settings := make([]*edgepb.ManagedSetting, 0, len(pairs))
	for _, p := range pairs {
		m := &edgepb.ManagedSetting{}
		if err := proto.Unmarshal(p.Value, m); err != nil {
			return nil, 0, fmt.Errorf("decode %q: %w", p.Key, err)
		}

		if id, _ := idOf(m); id != p.Key {
			return nil, 0, fmt.Errorf("%q holds the setting of %q",
				p.Key, id)
		}

		m.Revision = p.Index
		settings = append(settings, m)
	}

	return settings, index, nil
}

func (s *kv) Put(ctx context.Context, m *edgepb.ManagedSetting,
	expected uint64) (uint64, error) {
	id, err := idOf(m)
	if err != nil {
		return 0, err
	}

	stored := proto.CloneOf(m)
	stored.Revision = 0

	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(stored)
	if err != nil {
		return 0, err
	}

	if len(raw) > _maxValue {
		return 0, fmt.Errorf("%w: %d bytes, Consul takes %d",
			errTooLarge, len(raw), _maxValue)
	}

	revision, err := s.client.PutCAS(ctx, _prefix+id, raw, expected)

	return revision, conflictOf(err)
}

func (s *kv) Delete(ctx context.Context, id string, expected uint64) error {
	if err := checkId(id); err != nil {
		return err
	}

	return conflictOf(s.client.DeleteCAS(ctx, _prefix+id, expected))
}

// conflictOf err, or ErrConflict for the one of Consul.
func conflictOf(err error) error {
	if errors.Is(err, consul.ErrConflict) {
		return ErrConflict
	}

	return err
}

func (s *kv) Watch(ctx context.Context, fn func([]*edgepb.ManagedSetting)) {
	var after uint64

	follow(ctx, s.retry, func() ([]*edgepb.ManagedSetting, error) {
		settings, index, err := s.list(ctx, after)
		// an index going back is the one of a restored Consul: read anew;
		// so is a failure
		if index < after {
			index = 0
		}
		after = index

		return settings, err
	}, fn)
}
