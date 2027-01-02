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

package memory

import (
	"fmt"
	"strconv"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
)

// newBuilder the builder of the spaces of conf; Memory.Sync gives it what
// makes the reverse proxies.
func newBuilder(conf *settingpb.Config) (*space.Builder, error) {
	sealer, err := newSealer(conf)
	if err != nil {
		return nil, err
	}

	maxConns, err := upstreamMaxConns(conf)
	if err != nil {
		return nil, err
	}

	guard, err := upstreamGuard(conf)
	if err != nil {
		return nil, err
	}

	return &space.Builder{
		Upstream: upstream.Maker{MaxConns: maxConns, Guard: guard},
		Sealer:   sealer,
	}, nil
}

// newSealer the sealer of SZ_DATA_KEY, nil when it is not set: the edge
// then serves no certificate of centraldata.
func newSealer(conf *settingpb.Config) (*seal.Sealer, error) {
	key := conf.Get(settingpb.Sz_SZ_DATA_KEY)
	if key == "" {
		return nil, nil
	}

	return seal.NewSealer(key)
}

// _maxConnsLimit the highest bound on the connections to an upstream, as
// Upstream.max_conns validates it.
const _maxConnsLimit = 65535

// upstreamMaxConns the bound on the connections to an upstream of
// SZ_UPSTREAM_MAX_CONNS; unset: defaults.UpstreamMaxConns.
func upstreamMaxConns(conf *settingpb.Config) (int, error) {
	key := settingpb.Sz_SZ_UPSTREAM_MAX_CONNS

	value := conf.Get(key)
	if value == "" {
		return defaults.UpstreamMaxConns, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > _maxConnsLimit {
		return 0, fmt.Errorf("%s: %q: want 1 to %d", key, value,
			_maxConnsLimit)
	}

	return n, nil
}

// upstreamGuard the addresses SZ_UPSTREAM_DENY refuses for the upstreams,
// beside those no upstream has.
func upstreamGuard(conf *settingpb.Config) (szhttp.UpstreamGuard, error) {
	key := settingpb.Sz_SZ_UPSTREAM_DENY

	guard, err := szhttp.ParseUpstreamGuard(conf.Get(key))
	if err != nil {
		return guard, fmt.Errorf("%s: %w", key, err)
	}

	return guard, nil
}
