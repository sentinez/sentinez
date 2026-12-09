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
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sentinez/pkg/sztls"
	"github.com/sentinez/pkg/szuri"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

const (
	// _redisPrefix namespaces the keys of the cache in a shared Redis.
	_redisPrefix = "sz:cdn:"
	// _defaultPoolSize is the most connections to one node of the
	// cluster without ?pool_size: the lookups of the requests share them,
	// the writes take one.
	_defaultPoolSize = 4
	_maxPoolSize     = 1024
	// _poolTimeout bounds the wait for a free connection: past it the
	// lookup is a miss, the request goes upstream.
	_poolTimeout = 100 * time.Millisecond
	// _connMaxIdle closes a connection idle that long: the pool holds none
	// while the cache is not used.
	_connMaxIdle = time.Minute
	_dialTimeout = time.Second
)

// redisBackend keeps the entries in a Redis Cluster.
type redisBackend struct {
	client *redis.ClusterClient
}

// newRedisOf the store of u, redis:// or rediss://, with the TLS files of
// conf.
func newRedisOf(conf *settingpb.Config, u szuri.URI) (Store, error) {
	opts, err := redisOptions(u, sztls.FilesOf(conf))
	if err != nil {
		return nil, err
	}

	return NewRedis(opts), nil
}

// NewRedis a Store in the Redis Cluster of opts.
func NewRedis(opts *redis.ClusterOptions) Store {
	return newRemote(SchemeRedis,
		&redisBackend{client: redis.NewClusterClient(opts)})
}

// redisOptions the options of u: its hosts are seeds of the cluster, its
// user and password authenticate, ?pool_size bounds the connections to a
// node. Each node gets as few connections as it can: none until used,
// none kept idle past _connMaxIdle, no replica read, no retry.
func redisOptions(u szuri.URI, files sztls.Files) (*redis.ClusterOptions,
	error) {
	secure, err := u.Secure(SchemeRedis, SchemeRedisTLS)
	if err != nil {
		return nil, fmt.Errorf("cdn cache uri: %w", err)
	}

	if err := u.Require(); err != nil {
		return nil, fmt.Errorf("cdn cache uri: %w", err)
	}

	pool, err := poolSize(u)
	if err != nil {
		return nil, err
	}

	opts := clusterOptions(u.Hosts, pool)
	if u.User != nil {
		opts.Username = u.User.Username()
		opts.Password, _ = u.User.Password()
	}

	if secure {
		if opts.TLSConfig, err = files.ClientConfig(); err != nil {
			return nil, fmt.Errorf("cdn cache uri: %w", err)
		}
	}

	return opts, nil
}

// clusterOptions the options of a client of the seeds hosts holding at
// most pool connections to a node.
func clusterOptions(hosts []string, pool int) *redis.ClusterOptions {
	return &redis.ClusterOptions{
		Addrs:      hosts,
		ClientName: "szedge-cdn",
		// no CLIENT SETINFO on each new connection
		DisableIdentity: true,
		PoolSize:        pool,
		MaxActiveConns:  pool,
		MaxIdleConns:    pool,
		ConnMaxIdleTime: _connMaxIdle,
		PoolTimeout:     _poolTimeout,
		DialTimeout:     _dialTimeout,
		ReadTimeout:     _getTimeout,
		WriteTimeout:    _putTimeout,
		// a failed lookup is a miss: a retry would hold a connection longer
		MaxRetries: -1,
	}
}

// poolSize the ?pool_size of u, _defaultPoolSize without.
func poolSize(u szuri.URI) (int, error) {
	value := u.Query.Get("pool_size")
	if value == "" {
		return _defaultPoolSize, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > _maxPoolSize {
		return 0, fmt.Errorf("cdn cache uri: pool_size %q: want 1 to %d",
			value, _maxPoolSize)
	}

	return n, nil
}

func (b *redisBackend) get(ctx context.Context, key string) ([]byte,
	error) {
	v, err := b.client.Get(ctx, _redisPrefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, errMiss
	}

	return v, err
}

func (b *redisBackend) put(ctx context.Context, key string, value []byte,
	ttl time.Duration) error {
	return b.client.Set(ctx, _redisPrefix+key, value, ttl).Err()
}

func (b *redisBackend) close(context.Context) error {
	return b.client.Close()
}
