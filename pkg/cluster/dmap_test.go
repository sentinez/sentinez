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

package cluster

import (
	"testing"

	"github.com/olric-data/olric/config"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCDNCacheSize(t *testing.T) {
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
			got, err := CDNCacheSize(cacheSizeConfig(tt.give))
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCDNCacheSizeFails(t *testing.T) {
	for _, give := range []string{"0", "-1", "1048577", "1GiB"} {
		t.Run(give, func(t *testing.T) {
			_, err := CDNCacheSize(cacheSizeConfig(give))

			assert.Error(t, err)
		})
	}
}

func TestDMapsBoundsTheCDNMap(t *testing.T) {
	conf := config.New("local")
	require.NoError(t, dmaps(conf, cacheSizeConfig("8")))

	got := conf.DMaps.Custom[CDNMap]
	assert.Equal(t, 8<<20, got.MaxInuse)
	assert.Equal(t, config.LRUEviction, got.EvictionPolicy)
}

// cacheSizeConfig a config of SZ_CDN_CACHE_SIZE value, unset when empty.
func cacheSizeConfig(value string) *settingpb.Config {
	if value == "" {
		return &settingpb.Config{}
	}

	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_CDN_CACHE_SIZE.String(): value,
	}}
}
