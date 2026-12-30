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

// Package centraldatasvc implements the centraldata business logic.
package centraldatasvc

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx"
	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// CentralDataService holds the centraldata dependencies.
type CentralDataService struct {
	config *settingpb.Config
	memory centraldatarepos.Memory
	// tables the tables Sync may stream, in the order it streams them.
	tables []dbx.Table
}

// New creates a CentralDataService keeping its data in memory; tables are
// those Sync streams.
func New(config *settingpb.Config, memory centraldatarepos.Memory,
	tables ...dbx.Table) *CentralDataService {

	return &CentralDataService{
		config: config,
		memory: memory,
		tables: tables,
	}
}

// Memory the rows the service holds.
func (srv *CentralDataService) Memory() centraldatarepos.Memory {
	return srv.memory
}

// Tables the tables Sync streams.
func (srv *CentralDataService) Tables() []dbx.Table {
	return srv.tables
}

// Status reports the service health.
func (srv *CentralDataService) Status(_ context.Context,
	_ *centraldatapb.StatusRequest,
) (*centraldatapb.StatusResponse, error) {
	return &centraldatapb.StatusResponse{Msg: "ok"}, nil
}
