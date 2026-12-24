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

package secrulesets

import (
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildVersion a setting without a CRS version, the default of the
// console, runs the latest one.
func TestBuildVersion(t *testing.T) {
	tests := []struct {
		give    secpb.CRSVersion
		wantErr bool
	}{
		{give: secpb.CRSVersion_CRS_VERSION_UNSPECIFIED},
		{give: secpb.CRSVersion_CRS_VERSION_V4_16_0},
		{give: secpb.CRSVersion_CRS_VERSION_V4_17_0},
		{give: secpb.CRSVersion(99), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.give.String(), func(t *testing.T) {
			waf, err := Build(&secpb.Setting{
				Status: typepb.Status_STATUS_ACTIVE,
				Crs: &secpb.Crs{
					Mode:    secpb.EngineMode_ENGINE_MODE_ON,
					Version: tt.give,
				},
			})

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.NotNil(t, waf)
		})
	}
}
