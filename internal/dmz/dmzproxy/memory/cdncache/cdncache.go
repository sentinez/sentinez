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
// Package cdncache stores the responses the CDN rules of the edge cache:
// in the memory of the edge, in the Olric cluster of the edges, or in a
// Redis Cluster (SZ_CDN_CACHE_URI). Each store is bounded, and fails
// open: an error is a miss, or an entry not stored, never a failed
// request.
package cdncache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/sentinez/common/sznet/uri"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/cluster"
)

// The schemes of SZ_CDN_CACHE_URI.
const (
	_schemeMemory = "memory"
	_schemeOlric  = "olric"
	_schemeRedis  = "redis"
	// _schemeRedisTLS is _schemeRedis over TLS
	_schemeRedisTLS = "rediss"
)

const (
	_mib = 1 << 20
	// _defaultSizeMiB is the size of the cache without SZ_CDN_CACHE_SIZE
	_defaultSizeMiB = 256
	// _maxSizeMiB bounds SZ_CDN_CACHE_SIZE: 1 TiB
	_maxSizeMiB = 1 << 20
	// _defaultShare is the share of a tenant, in percent, without
	// SZ_CDN_CACHE_SHARE
	_defaultShare = 25
)

// Entry is a cached response.
type Entry struct {
	StatusCode int
	Headers    map[string][][]byte
	Body       []byte
}

// Store keeps the entries by key. The []byte of its arguments and the names
// of the headers are not kept, they may be of a buffer used again: a store
// copies what it keeps.
type Store interface {
	// Get the entry of key; ok is false for none, or when the store
	// fails. The entry is shared: it must not be written.
	Get(ctx context.Context, key []byte) (e *Entry, ok bool)
	// Set keeps e, a response of tenant, under key for ttl, or drops it
	// when the store is full or fails: a remote store writes it in the
	// background. A key is of one tenant.
	Set(tenant string, key []byte, e *Entry, ttl time.Duration)
	// Drop forgets the entries of tenant, which the edge serves no more. A
	// remote store keeps them until they expire: another edge may serve it.
	Drop(tenant string)
	// Close releases the store; the entries it holds in memory are lost.
	Close(ctx context.Context) error
}

// New the store of conf (SZ_CDN_CACHE_URI): memory:// when unset, olric://
// on the node n this edge runs, redis:// or rediss:// a Redis Cluster.
func New(conf *settingpb.Config, n node) (Store, error) {
	raw := conf.Get(settingpb.Sz_SZ_CDN_CACHE_URI)
	if raw == "" {
		raw = _schemeMemory + "://"
	}

	u, err := uri.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("cdn cache uri: %w", err)
	}

	switch u.Scheme {
	case _schemeMemory:
		return newMemoryOf(conf)
	case _schemeOlric:
		if len(u.Hosts) > 0 {
			return nil, errOlricHost
		}

		return newOlric(n), nil
	case _schemeRedis, _schemeRedisTLS:
		return newRedisOf(conf, u)
	}

	return nil, fmt.Errorf("cdn cache uri: %w", u.Want(_schemeMemory,
		_schemeOlric, _schemeRedis, _schemeRedisTLS))
}

// newMemoryOf the Memory of conf: SZ_CDN_CACHE_SIZE, shared between the
// tenants by SZ_CDN_CACHE_SHARE.
func newMemoryOf(conf *settingpb.Config) (Store, error) {
	size, err := Size(conf)
	if err != nil {
		return nil, err
	}

	key := settingpb.Sz_SZ_CDN_CACHE_SHARE

	share, err := parseInt(key.String(), conf.Get(key), _defaultShare,
		_wholeShare)
	if err != nil {
		return nil, err
	}

	return NewMemory(size, share), nil
}

// Size is the most bytes the cache holds, SZ_CDN_CACHE_SIZE in MiB: the
// whole cache in memory://, the share of each node in olric://.
func Size(conf *settingpb.Config) (int, error) {
	key := settingpb.Sz_SZ_CDN_CACHE_SIZE

	n, err := parseInt(key.String(), conf.Get(key), _defaultSizeMiB,
		_maxSizeMiB)
	if err != nil {
		return 0, err
	}

	return n * _mib, nil
}

// OlricLRU the bound of the DMap of olric:// on each node, Size: the
// cluster sets it when it starts.
func OlricLRU(conf *settingpb.Config) (cluster.LRU, error) {
	size, err := Size(conf)
	if err != nil {
		return cluster.LRU{}, err
	}

	return cluster.LRU{Name: _olricMap, MaxInuse: size}, nil
}

// parseInt value, an int of 1 to maxN named name; def when empty.
func parseInt(name, value string, def, maxN int) (int, error) {
	if value == "" {
		return def, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > maxN {
		return 0, fmt.Errorf("%s: %q: want 1 to %d", name, value, maxN)
	}

	return n, nil
}
