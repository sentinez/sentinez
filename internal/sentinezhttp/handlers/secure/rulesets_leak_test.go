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
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrulesets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _sqlError what a MySQL client prints on a broken query.
const _sqlError = "You have an error in your SQL syntax; check the manual " +
	"that corresponds to your MySQL server version"

// TestSecRulesetResponseGroups a response group named in the categories
// inspects the textual bodies; without one they are streamed as before.
//
//nolint:funlen
func TestSecRulesetResponseGroups(t *testing.T) {
	leakages := []secpb.Category{secpb.Category_CATEGORY_DATA_LEAKAGES_SQL}

	tests := []struct {
		name           string
		giveCategories []secpb.Category
		giveType       string
		giveBody       string
		want           int
		wantHeld       bool
	}{
		{
			name:           "leak",
			giveCategories: leakages,
			giveType:       "text/html; charset=utf-8",
			giveBody:       _sqlError,
			want:           http.StatusForbidden,
			wantHeld:       true,
		},
		{
			name:           "clean",
			giveCategories: leakages,
			giveType:       "text/html",
			giveBody:       "<p>hello</p>",
			want:           http.StatusOK,
			wantHeld:       true,
		},
		{
			name:           "past what is inspected",
			giveCategories: leakages,
			giveType:       "text/plain",
			giveBody:       strings.Repeat("a ", 512<<10) + _sqlError,
			want:           http.StatusOK,
			wantHeld:       true,
		},
		{
			name:           "event stream",
			giveCategories: leakages,
			giveType:       "text/event-stream",
			giveBody:       "data: 1\n\n",
			want:           http.StatusOK,
		},
		{
			name: "request groups",
			giveCategories: []secpb.Category{
				secpb.Category_CATEGORY_SQLI,
			},
			giveType: "text/html",
			giveBody: _sqlError,
			want:     http.StatusOK,
		},
		{
			name:     "every group by default",
			giveType: "text/html",
			giveBody: _sqlError,
			want:     http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			waf, err := secrulesets.Build(&secpb.Setting{
				Status: typepb.Status_STATUS_ACTIVE,
				Crs: &secpb.Crs{
					Mode:       secpb.EngineMode_ENGINE_MODE_ON,
					Version:    secpb.CRSVersion_CRS_VERSION_V4_17_0,
					Threshold:  &secpb.AnomalyThreshold{Outbound: 4},
					Categories: tt.giveCategories,
				},
			})
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			ctx := newTestContext(http.MethodGet, "/", "", rec)
			next := chains.HandlerFunc(func(ctx szhttp.Context) error {
				ctx.SetResponseHeader([]byte("Content-Type"),
					[]byte(tt.giveType))
				ctx.SetStatusCode(http.StatusOK)
				ctx.SetBody([]byte(tt.giveBody))
				assert.Equal(t, tt.wantHeld, rec.Body.Len() == 0)

				return nil
			})

			require.NoError(t, newTestRuleset().serve(ctx, waf, next))
			assert.Equal(t, tt.want, rec.Code)
			if tt.want == http.StatusOK {
				assert.Equal(t, tt.giveBody, rec.Body.String())
			} else {
				assert.NotContains(t, rec.Body.String(), _sqlError)
			}
		})
	}
}
