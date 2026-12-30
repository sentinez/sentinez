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

// Package engines picks the dbx.Platform of a process from its config: the
// one place that knows every platform.
package engines

import (
	"fmt"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// Open returns the Platform named by SZ_DATABASE_ENGINE, PostgreSQL when
// unset; an error naming it when unknown.
func Open(conf *settingpb.Config) (dbx.Platform, error) {
	switch name := conf.Get(settingpb.Sz_SZ_DATABASE_ENGINE); name {
	case "", postgres.Name:
		return postgres.New(conf), nil
	default:
		return nil, fmt.Errorf("%s: unknown engine %q",
			settingpb.Sz_SZ_DATABASE_ENGINE, name)
	}
}
