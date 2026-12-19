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
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/sentinez/pkg/sznet/szuri"
	"github.com/sentinez/pkg/szsecurity/sztls"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRedisStoresInTheCluster runs a Store on miniredis, a cluster of one
// node owning every slot.
func TestRedisStoresInTheCluster(t *testing.T) {
	srv := miniredis.RunT(t)

	opts, err := redisOptions(mustParse(t, "redis://"+srv.Addr()),
		sztls.Files{})
	require.NoError(t, err)

	s := newRedis(opts)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	_, ok := s.Get(context.Background(), []byte("k"))
	assert.False(t, ok)

	s.Set([]byte("k"), entry(8), time.Minute)
	require.Eventually(t, func() bool {
		return srv.Exists(_redisPrefix + "k")
	}, time.Second, time.Millisecond)

	assert.Equal(t, time.Minute, srv.TTL(_redisPrefix+"k"))

	got, ok := s.Get(context.Background(), []byte("k"))
	require.True(t, ok)
	assert.Equal(t, entry(8), got)
}

func TestRedisOptions(t *testing.T) {
	opts, err := redisOptions(
		mustParse(t, "rediss://u:p%40ss@r1:6379,r2:6379?pool_size=2"),
		sztls.Files{})
	require.NoError(t, err)

	assert.Equal(t, []string{"r1:6379", "r2:6379"}, opts.Addrs)
	assert.Equal(t, "u", opts.Username)
	assert.Equal(t, "p@ss", opts.Password)
	assert.NotNil(t, opts.TLSConfig)
	assert.Equal(t, 2, opts.PoolSize)
	assert.Equal(t, 2, opts.MaxActiveConns)
	assert.Zero(t, opts.MinIdleConns, "no connection opened ahead")
	assert.False(t, opts.ReadOnly, "no connection to the replicas")
}

func TestRedisOptionsDefaultPool(t *testing.T) {
	opts, err := redisOptions(mustParse(t, "redis://r1:6379"),
		sztls.Files{})
	require.NoError(t, err)

	assert.Equal(t, _defaultPoolSize, opts.PoolSize)
	assert.Nil(t, opts.TLSConfig)
}

func TestRedisOptionsFail(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"no host", "redis://"},
		{"pool size 0", "redis://r1?pool_size=0"},
		{"pool size not a number", "redis://r1?pool_size=many"},
		{"pool size too large", "redis://r1?pool_size=1025"},
		{"other scheme", "kafka://r1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := redisOptions(mustParse(t, tt.give), sztls.Files{})

			assert.Error(t, err)
		})
	}
}

func mustParse(t *testing.T, s string) szuri.URI {
	t.Helper()

	u, err := szuri.Parse(s)
	require.NoError(t, err)

	return u
}
