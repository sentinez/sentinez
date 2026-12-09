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
	"sync"
	"sync/atomic"
	"time"

	"github.com/olric-data/olric"
	"github.com/sentinez/sentinez/pkg/cluster"
)

var errOlricHost = errors.New(
	"cdn cache uri: olric:// takes no host: the cache is on the Olric " +
		"node of this edge")

// node is the Olric node of this edge, a *cluster.Cluster.
type node interface {
	DMap(name string) (olric.DMap, error)
	Ready() <-chan struct{}
}

var _ node = (*cluster.Cluster)(nil)

// olricBackend keeps the entries in cluster.CDNMap, through the node of
// this edge: no connection of its own.
type olricBackend struct {
	node node

	mu sync.Mutex
	// dm is set once the node is ready: Olric opens no DMap before
	dm atomic.Pointer[olric.DMap]
}

// NewOlric a Store in the DMap cluster.CDNMap of n, shared by the edges
// of the cluster; each node holds its share in at most CDNCacheSize
// bytes, evicting the least recently used entries. An entry larger than
// a table of Olric (1 MiB) is not kept. Until n is ready, a lookup is a
// miss and an entry is not kept.
func NewOlric(n node) Store {
	return newRemote(SchemeOlric, &olricBackend{node: n})
}

func (b *olricBackend) get(ctx context.Context, key string) ([]byte,
	error) {
	dm, err := b.dmap()
	if err != nil {
		return nil, err
	}

	resp, err := dm.Get(ctx, key)
	if errors.Is(err, olric.ErrKeyNotFound) {
		return nil, errMiss
	}

	if err != nil {
		return nil, err
	}

	return resp.Byte()
}

func (b *olricBackend) put(ctx context.Context, key string, value []byte,
	ttl time.Duration) error {
	dm, err := b.dmap()
	if errors.Is(err, errMiss) {
		// not ready: the entry is not kept
		return nil
	}

	if err != nil {
		return err
	}

	err = dm.Put(ctx, key, value, olric.EX(ttl))
	if errors.Is(err, olric.ErrEntryTooLarge) {
		// past the table size of the node (1 MiB): goes upstream
		return nil
	}

	return err
}

// close is a no-op: the DMap lives as long as the node.
func (*olricBackend) close(context.Context) error { return nil }

// dmap the DMap of the cache, opened once the node is ready; errMiss
// before.
func (b *olricBackend) dmap() (olric.DMap, error) {
	if dm := b.dm.Load(); dm != nil {
		return *dm, nil
	}

	select {
	case <-b.node.Ready():
	default:
		return nil, errMiss
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if dm := b.dm.Load(); dm != nil {
		return *dm, nil
	}

	dm, err := b.node.DMap(cluster.CDNMap)
	if err != nil {
		return nil, err
	}

	b.dm.Store(&dm)

	return dm, nil
}
