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

package secure

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrulesets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSecRulesetDefaultThreshold without a threshold of its own a setting
// has the ones of the CRS: one critical match blocks a request, one error
// match a response.
//
//nolint:funlen
func TestSecRulesetDefaultThreshold(t *testing.T) {
	const (
		critical = "/?id=1%27%20or%20%271%27=%271"
		clean    = "/?id=1"
	)

	tests := []struct {
		name       string
		give       *secpb.AnomalyThreshold
		giveTarget string
		giveLevel  uint32
		giveStatus int
		want       int
	}{
		{name: "none", giveTarget: critical, want: http.StatusForbidden},
		{
			name:       "0",
			give:       &secpb.AnomalyThreshold{},
			giveTarget: critical,
			want:       http.StatusForbidden,
		},
		{
			name:       "above one match",
			give:       &secpb.AnomalyThreshold{Inbound: 6},
			giveTarget: critical,
			want:       http.StatusOK,
		},
		{
			// rule 950100 scores 4 for a status of 5xx
			name:       "response, 0",
			give:       &secpb.AnomalyThreshold{EarlyBlocking: true},
			giveTarget: clean,
			giveLevel:  2,
			giveStatus: http.StatusInternalServerError,
			want:       http.StatusForbidden,
		},
		{
			name: "response, above one match",
			give: &secpb.AnomalyThreshold{
				Outbound: 5, EarlyBlocking: true,
			},
			giveTarget: clean,
			giveLevel:  2,
			giveStatus: http.StatusInternalServerError,
			want:       http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			waf, err := secrulesets.Build(&secpb.Setting{
				Status: typepb.Status_STATUS_ACTIVE,
				Crs: &secpb.Crs{
					Mode:          secpb.EngineMode_ENGINE_MODE_ON,
					Version:       secpb.CRSVersion_CRS_VERSION_V4_17_0,
					ParanoiaLevel: tt.giveLevel,
					Threshold:     tt.give,
					Categories: []secpb.Category{
						secpb.Category_CATEGORY_SQLI,
						secpb.Category_CATEGORY_DATA_LEAKAGES,
					},
				},
			})
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			ctx := newTestContext(http.MethodGet, tt.giveTarget, "", rec)
			next := chains.HandlerFunc(func(ctx szhttp.Context) error {
				ctx.SetStatusCode(max(tt.giveStatus, http.StatusOK))
				return nil
			})

			require.NoError(t, newTestRuleset().serve(ctx, waf, next))
			assert.Equal(t, tt.want, rec.Code)
		})
	}
}
