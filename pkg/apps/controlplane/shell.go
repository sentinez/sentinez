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

package controlplane

import (
	"fmt"

	platformsvc "github.com/sentinez/controlplane/apps/platform/v1/service"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// shellOptions the client of szshell for the platform service, none without
// SZ_SHELL_URI. It connects at its first call, so that szshell may be down,
// and lives as long as the process.
func shellOptions(conf *settingpb.Config) ([]platformsvc.Option, error) {
	key := settingpb.Sz_SZ_SHELL_URI

	uri := conf.Get(key)
	if uri == "" {
		return nil, nil
	}

	client, _, err := clients.DialShell(uri, connection.TLSFromConfig(conf))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}

	return []platformsvc.Option{platformsvc.WithShell(client)}, nil
}
