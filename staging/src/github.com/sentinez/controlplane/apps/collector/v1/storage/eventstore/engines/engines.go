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

// Package engines picks the eventstore.Engine a process stores the analytic
// events in, from its config: the one place that knows every engine.
package engines

import (
	"fmt"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// The values of SZ_ANALYTIC_ENGINE.
const (
	Timescale = "timescale"
)

// Open returns the engine named by SZ_ANALYTIC_ENGINE, TimescaleDB when
// unset; an error naming it when unknown.
func Open(conf *settingpb.Config) (eventstore.Engine, error) {
	switch name := conf.Get(settingpb.Sz_SZ_ANALYTIC_ENGINE); name {
	case "", Timescale:
		return timescale.New(conf), nil
	default:
		return nil, fmt.Errorf("%s: unknown engine %q",
			settingpb.Sz_SZ_ANALYTIC_ENGINE, name)
	}
}
