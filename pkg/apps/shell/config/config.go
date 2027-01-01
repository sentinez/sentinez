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

package config

import (
	"github.com/sentinez/core/szflag"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/appconfig"
)

var _provider = appconfig.New(appconfig.Spec{
	Meta:    shellpb.GetMetaShell(),
	EnvFile: "./cmd/szshell/v1/.env",
	Flags:   []szflag.Flag{szflag.TLS()},
	Keys: []settingpb.Sz{
		settingpb.Sz_SZ_ADDRESS,
		settingpb.Sz_SZ_CLIENT_ORIGIN,
		settingpb.Sz_SZ_CONSUL_URI,
		settingpb.Sz_SZ_SHELL_GRPC_ADDRESS,
		settingpb.Sz_SZ_SHELL_PUBLIC_URL,
		settingpb.Sz_SZ_SHELL_IMAGE,
		settingpb.Sz_SZ_SHELL_RUNTIME,
		settingpb.Sz_SZ_SHELL_CONTAINER,
		settingpb.Sz_SZ_TLS_CA,
		settingpb.Sz_SZ_TLS_CERT,
		settingpb.Sz_SZ_TLS_KEY,
		settingpb.Sz_SZ_OTLP_INTERNAL_URI,
	},
})

// Config loads the config once and returns it: the flags, and the env from
// the environment and from Consul (see appconfig).
func Config() (*settingpb.Config, error) {
	return _provider.Config()
}
