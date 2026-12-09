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

package cdncache

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/olric-data/olric"
	"github.com/sentinez/sentinez/pkg/cluster"
)

const (
	// _olricMap is the DMap of the cache, bounded by OlricLRU.
	_olricMap = "sz.cdn"
	// _olricMaxValue is the table size of an Olric node: a larger entry
	// does not fit, so it is not sent.
	_olricMaxValue = 1 << 20
)

var (
	errOlricHost = errors.New(
		"cdn cache uri: olric:// takes no host: the cache is on the " +
			"Olric node of this edge")
	// errNotReady is returned before the node accepts operations.
	errNotReady = errors.New("cdn cache: olric node not ready")
)

// node is the Olric node of this edge, a *cluster.Cluster.
type node interface {
	DMap(name string) (olric.DMap, error)
	Ready() <-chan struct{}
}

var _ node = (*cluster.Cluster)(nil)

// olricBackend keeps the entries in _olricMap, through the node of this
// edge: no connection of its own.
type olricBackend struct {
	node node
	// dm is set once the node is ready: Olric opens no DMap before
	dm atomic.Pointer[olric.DMap]
}

// newOlric a Store in the DMap _olricMap of n, shared by the edges of the
// cluster, each node holding its share within OlricLRU. An entry over
// _olricMaxValue is not kept. Until n is ready, a lookup is a miss and an
// entry is not kept.
func newOlric(n node) Store {
	return newRemote(_schemeOlric, &olricBackend{node: n}, _olricMaxValue)
}

func (b *olricBackend) get(ctx context.Context, key []byte) ([]byte,
	error) {
	dm, err := b.dmap()
	if errors.Is(err, errNotReady) {
		return nil, errMiss
	}

	if err != nil {
		return nil, err
	}

	resp, err := dm.Get(ctx, string(key))
	if errors.Is(err, olric.ErrKeyNotFound) {
		return nil, errMiss
	}

	if err != nil {
		return nil, err
	}

	return resp.Byte()
}

func (b *olricBackend) put(ctx context.Context, key, value []byte,
	ttl time.Duration) error {
	dm, err := b.dmap()
	if errors.Is(err, errNotReady) {
		return nil
	}

	if err != nil {
		return err
	}

	err = dm.Put(ctx, string(key), value, olric.EX(ttl))
	if errors.Is(err, olric.ErrEntryTooLarge) {
		// the key and the metadata took it past a table: goes upstream
		return nil
	}

	return err
}

// close is a no-op: the DMap lives as long as the node.
func (*olricBackend) close(context.Context) error { return nil }

// dmap the DMap of the cache, opened once the node is ready; errNotReady
// before. Two first callers may both open it: the handles are the same
// map.
func (b *olricBackend) dmap() (olric.DMap, error) {
	if dm := b.dm.Load(); dm != nil {
		return *dm, nil
	}

	select {
	case <-b.node.Ready():
	default:
		return nil, errNotReady
	}

	dm, err := b.node.DMap(_olricMap)
	if err != nil {
		return nil, err
	}

	b.dm.CompareAndSwap(nil, &dm)

	return dm, nil
}
