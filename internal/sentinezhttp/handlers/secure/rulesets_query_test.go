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
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secrulesets"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSecRulesetRawHashInQuery the arguments after a raw "#", which
// net/http keeps in the query and the edge forwards, are inspected.
//
//nolint:funlen
func TestSecRulesetRawHashInQuery(t *testing.T) {
	const sqli = "id=1%27%20union%20select%20password%20from%20users--%20-"

	injections := []secpb.Category{
		secpb.Category_CATEGORY_RCE,
		secpb.Category_CATEGORY_XSS,
		secpb.Category_CATEGORY_SQLI,
	}

	tests := []struct {
		name           string
		giveThreshold  uint32
		giveCategories []secpb.Category
	}{
		{name: "default threshold, all categories"},
		{name: "default threshold", giveCategories: injections},
		{
			name:           "threshold 5",
			giveThreshold:  5,
			giveCategories: injections,
		},
		{name: "threshold 5, all categories", giveThreshold: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			waf, err := secrulesets.Build(&secpb.Setting{
				Status: typepb.Status_STATUS_ACTIVE,
				Crs: &secpb.Crs{
					Mode:       secpb.EngineMode_ENGINE_MODE_ON,
					Version:    secpb.CRSVersion_CRS_VERSION_V4_17_0,
					Categories: tt.giveCategories,
					Threshold: &secpb.AnomalyThreshold{
						Inbound: tt.giveThreshold,
					},
				},
			})
			require.NoError(t, err)

			for _, prefix := range []string{"", "q=1&", "q=1#&"} {
				query := prefix + sqli
				rec := httptest.NewRecorder()
				req := newTestRequest(http.MethodGet, "/s?"+query, "")
				req.RequestURI = "/s?" + query
				ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})

				err := newTestRuleset().serve(ctx, waf, failNext(t))

				require.NoError(t, err)
				assert.Equal(t, http.StatusForbidden, rec.Code, query)
			}
		})
	}
}
