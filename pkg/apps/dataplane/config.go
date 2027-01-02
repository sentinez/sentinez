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

package dataplane

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"time"

	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
)

// _maxFloodBlock the most seconds of SZ_DATAPLANE_FLOOD_BLOCK, a day.
const _maxFloodBlock = 24 * 60 * 60

// optionsOf the edge port and the flood limits of conf, and the _idleAfter of
// the meter.
func optionsOf(conf *settingpb.Config) (dmztransport.Options, error) {
	port, errPort := uintOf(conf, settingpb.Sz_SZ_DATAPLANE_EDGE_PORT,
		defaults.DataplaneEdgePort, 1, 1<<16-1)
	packets, errPackets := uintOf(conf,
		settingpb.Sz_SZ_DATAPLANE_FLOOD_PACKETS, "0", 0, 1<<32-1)
	connections, errConnections := uintOf(conf,
		settingpb.Sz_SZ_DATAPLANE_FLOOD_CONNECTIONS, "0", 0, 1<<32-1)
	ban, errBan := uintOf(conf, settingpb.Sz_SZ_DATAPLANE_FLOOD_BLOCK,
		defaults.DataplaneFloodBlock, 1, _maxFloodBlock)

	return dmztransport.Options{
		EdgePort: uint16(port),
		Flood: dmztransport.FloodLimits{
			Packets:     uint32(packets),
			Connections: uint32(connections),
			Ban:         time.Duration(ban) * time.Second,
		},
		IdleAfter: _idleAfter,
	}, errors.Join(errPort, errPackets, errConnections, errBan)
}

// uintOf the number of key, fallback when unset, from least to most.
func uintOf(conf *settingpb.Config, key settingpb.Sz, fallback string,
	least, most uint64) (uint64, error) {
	value := conf.GetDefault(key, fallback)

	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil || n < least || n > most {
		return 0, fmt.Errorf("%s: %q: want %d to %d", key, value, least,
			most)
	}

	return n, nil
}

// networksOf the comma-separated CIDRs and IPs of key.
func networksOf(conf *settingpb.Config,
	key settingpb.Sz) ([]netip.Prefix, error) {
	networks, err := szhttp.ParsePrefixes(conf.Get(key))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}

	return networks, nil
}
