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

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPicksTheStore(t *testing.T) {
	tests := []struct {
		name string
		give string
		want any
	}{
		{"unset", "", &Memory{}},
		{"memory", "memory://", &Memory{}},
		{"redis", "redis://r1:6379,r2:6379", &remote{}},
		{"rediss", "rediss://r1:6379", &remote{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(settingOf(tt.give, ""), nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = s.Close(context.Background()) })

			assert.IsType(t, tt.want, s)
		})
	}
}

func TestNewFails(t *testing.T) {
	tests := []struct {
		name     string
		giveURI  string
		giveSize string
	}{
		{"olric with a host", "olric://o1:3320", ""},
		{"other scheme", "memcached://m1", ""},
		{"no scheme", "r1:6379", ""},
		{"size 0", "", "0"},
		{"size not a number", "memory://", "big"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(settingOf(tt.giveURI, tt.giveSize), nil)

			assert.Error(t, err)
		})
	}
}

// settingOf a config of SZ_CDN_CACHE_URI uri and SZ_CDN_CACHE_SIZE size,
// each unset when empty.
func settingOf(uri, size string) *settingpb.Config {
	env := map[string]string{}
	if uri != "" {
		env[settingpb.Sz_SZ_CDN_CACHE_URI.String()] = uri
	}

	if size != "" {
		env[settingpb.Sz_SZ_CDN_CACHE_SIZE.String()] = size
	}

	return &settingpb.Config{Env: env}
}

func TestSize(t *testing.T) {
	tests := []struct {
		name string
		give string
		want int
	}{
		{"unset", "", 256 << 20},
		{"set", "64", 64 << 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Size(settingOf("", tt.give))
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSizeFails(t *testing.T) {
	for _, give := range []string{"0", "-1", "1048577", "1GiB"} {
		t.Run(give, func(t *testing.T) {
			_, err := Size(settingOf("", give))

			assert.Error(t, err)
		})
	}
}

func TestOlricLRU(t *testing.T) {
	got, err := OlricLRU(settingOf("", "8"))
	require.NoError(t, err)

	assert.Equal(t, cluster.LRU{Name: _olricMap, MaxInuse: 8 << 20}, got)
}

func TestShare(t *testing.T) {
	tests := []struct {
		name string
		give string
		// want the share of a tenant in a shard of the 256 MiB, -1 for an
		// error
		want int64
	}{
		{"unset", "", 4 << 20},
		{"one tenant", "100", 16 << 20},
		{"least", "1", (16 << 20) / 100},
		{"zero", "0", -1},
		{"over the whole", "101", -1},
		{"not a number", "25%", -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := settingOf("", "")
			conf.Env[settingpb.Sz_SZ_CDN_CACHE_SHARE.String()] = tt.give

			s, err := New(conf, nil)
			if tt.want < 0 {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			m, ok := s.(*Memory)
			require.True(t, ok)
			assert.Equal(t, tt.want, m.shards[0].share)
		})
	}
}
