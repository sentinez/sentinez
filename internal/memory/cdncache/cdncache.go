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

// Package cdncache stores the responses the CDN rules of the edge cache:
// in the memory of the edge, in the Olric cluster of the edges, or in a
// Redis Cluster (SZ_CDN_CACHE_URI). Each store is bounded, and fails
// open: an error is a miss, or an entry not stored, never a failed
// request.
package cdncache

import (
	"context"
	"fmt"
	"time"

	"github.com/sentinez/pkg/szuri"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/cluster"
)

// The schemes of SZ_CDN_CACHE_URI.
const (
	SchemeMemory = "memory"
	SchemeOlric  = "olric"
	SchemeRedis  = "redis"
	// SchemeRedisTLS is SchemeRedis over TLS
	SchemeRedisTLS = "rediss"
)

// Entry is a cached response.
type Entry struct {
	StatusCode int
	Headers    map[string][][]byte
	Body       []byte
}

// Store keeps the entries by key. The []byte of its arguments are not
// kept: a store copies what it keeps.
type Store interface {
	// Get the entry of key; ok is false for none, or when the store
	// fails. The entry is shared: it must not be written.
	Get(ctx context.Context, key []byte) (e *Entry, ok bool)
	// Set keeps e under key for ttl, or drops it when the store is full or
	// fails: a remote store writes it in the background.
	Set(key []byte, e *Entry, ttl time.Duration)
	// Close releases the store; the entries it holds in memory are lost.
	Close(ctx context.Context) error
}

// New the store of conf (SZ_CDN_CACHE_URI): memory:// when unset, olric://
// on the cluster c this edge runs, redis:// or rediss:// a Redis Cluster.
func New(conf *settingpb.Config, c *cluster.Cluster) (Store, error) {
	raw := conf.Get(settingpb.Sz_SZ_CDN_CACHE_URI)
	if raw == "" {
		return newMemoryOf(conf)
	}

	u, err := szuri.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("cdn cache uri: %w", err)
	}

	switch u.Scheme {
	case SchemeMemory:
		return newMemoryOf(conf)
	case SchemeOlric:
		if len(u.Hosts) > 0 {
			return nil, errOlricHost
		}

		return NewOlric(c), nil
	case SchemeRedis, SchemeRedisTLS:
		return newRedisOf(conf, u)
	}

	return nil, fmt.Errorf("cdn cache uri: %w", u.Want(SchemeMemory,
		SchemeOlric, SchemeRedis, SchemeRedisTLS))
}

// newMemoryOf the memory store of SZ_CDN_CACHE_SIZE.
func newMemoryOf(conf *settingpb.Config) (Store, error) {
	size, err := cluster.CDNCacheSize(conf)
	if err != nil {
		return nil, err
	}

	return NewMemory(size), nil
}
