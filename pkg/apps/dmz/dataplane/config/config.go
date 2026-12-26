// Copyright 2025 Duc-Hung Ho.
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

package config

import (
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/appconfig"
)

var _provider = appconfig.New(appconfig.Spec{
	Meta:    dataplanepb.GetMetaDataplane(),
	EnvFile: ".env",
	Keys: []settingpb.Sz{
		settingpb.Sz_SZ_HOSTNAME,
		settingpb.Sz_SZ_ADDRESS,
		settingpb.Sz_SZ_SECRET_KEY,
		settingpb.Sz_SZ_OTLP_INTERNAL_URI,
		settingpb.Sz_SZ_DATAPLANE_INTERFACE,
		settingpb.Sz_SZ_DATAPLANE_EDGE_PORT,
		settingpb.Sz_SZ_DATAPLANE_BLOCKLIST,
		settingpb.Sz_SZ_DATAPLANE_ALLOWLIST,
		settingpb.Sz_SZ_DATAPLANE_FLOOD_PACKETS,
		settingpb.Sz_SZ_DATAPLANE_FLOOD_CONNECTIONS,
		settingpb.Sz_SZ_DATAPLANE_FLOOD_BLOCK,
		// where the bandwidth of the resources goes
		settingpb.Sz_SZ_KAFKA_URI,
		// the edges, told by their service token
		settingpb.Sz_SZ_SERVICE_KEY,
		settingpb.Sz_SZ_TLS_CA,
		settingpb.Sz_SZ_TLS_CERT,
		settingpb.Sz_SZ_TLS_KEY,
	},
})

// Config loads the config once and returns it: the flags, and the env from
// the environment and from Consul (see appconfig).
func Config() (*settingpb.Config, error) {
	return _provider.Config()
}
