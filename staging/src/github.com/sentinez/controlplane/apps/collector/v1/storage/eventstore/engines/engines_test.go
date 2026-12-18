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

package engines

import (
	"testing"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/timescale"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func confOf(engine string) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_ANALYTIC_ENGINE.String(): engine}}
}

func TestOpen(t *testing.T) {
	for _, give := range []string{"", Timescale} {
		t.Run("engine "+give, func(t *testing.T) {
			engine, err := Open(confOf(give))

			require.NoError(t, err)
			assert.IsType(t, &timescale.Engine{}, engine)
		})
	}
}

func TestOpenUnknown(t *testing.T) {
	_, err := Open(confOf("sqlite"))

	assert.EqualError(t, err,
		`SZ_ANALYTIC_ENGINE: unknown engine "sqlite"`)
}
