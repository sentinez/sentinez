// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package secure

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secrulesets"
	secrulesetpool "github.com/sentinez/sentinez/pkg/pools/secruleset"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// _queryLimitRule refuses the queries of more arguments than inspected.
const _queryLimitRule = 200004

// eventLog keeps the events logged, which are pooled: only their rules.
type eventLog struct {
	szlog.LogCloser
	rules    []int32
	behavior secpb.RuleBehavior
}

func (l *eventLog) Info(_ string, event proto.Message, closer io.Closer) {
	if e, ok := event.(*secrulesetpool.SecRulesetEvent); ok {
		l.rules = append(l.rules, e.GetMatchedRuleIds()...)
		l.behavior = e.GetBehavior()
	}

	_ = closer.Close()
}

// getRuleset sends a query through the CRS, only its SQLi rules loaded, and
// reports the status the client gets, 200 from the upstream, and the log.
func getRuleset(
	t *testing.T, mode secpb.EngineMode, policy *secpb.RequestPolicy,
	query string,
) (int, *eventLog) {
	t.Helper()

	waf, err := secrulesets.Build(&secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs: &secpb.Crs{
			Mode:       mode,
			Version:    secpb.CRSVersion_CRS_VERSION_V4_17_0,
			Categories: []secpb.Category{secpb.Category_CATEGORY_SQLI},
			Threshold:  &secpb.AnomalyThreshold{Inbound: 5},
			Request:    policy,
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	ctx := newTestContext(http.MethodGet, "/api?"+query, "", rec)
	log := &eventLog{}

	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		ctx.SetStatusCode(http.StatusOK)
		return nil
	})
	require.NoError(t, (&SecRuleset{log: log}).serve(ctx, waf, next))

	return rec.Code, log
}

// TestSecRulesetQueryArguments a query of more arguments than the WAF
// inspects is refused, whether it reads the bodies or not.
//
//nolint:funlen
func TestSecRulesetQueryArguments(t *testing.T) {
	sqli := "id=" + url.QueryEscape(_sqli)
	policies := map[string]*secpb.RequestPolicy{
		"no policy":   nil,
		"body access": {BodyAccess: true},
		"no body":     {BodyAccess: false},
	}
	tests := []struct {
		name      string
		giveQuery string
		want      int
		wantLimit bool // named in the event
	}{
		{"injection", strings.Repeat("a=1&", 10) + sqli,
			http.StatusForbidden, false},
		{"last inspected", strings.Repeat("a=1&", 999) + sqli,
			http.StatusForbidden, false},
		{"at the limit", strings.Repeat("a=1&", 1000),
			http.StatusOK, false},
		{"injection past the limit", strings.Repeat("a=1&", 1000) + sqli,
			http.StatusBadRequest, true},
	}

	for _, tt := range tests {
		for name, policy := range policies {
			t.Run(tt.name+", "+name, func(t *testing.T) {
				status, log := getRuleset(t,
					secpb.EngineMode_ENGINE_MODE_ON, policy, tt.giveQuery)
				assert.Equal(t, tt.want, status)
				assertLimitRule(t, log, tt.wantLimit,
					secpb.RuleBehavior_RULE_BEHAVIOR_DENY)

				status, log = getRuleset(t,
					secpb.EngineMode_ENGINE_MODE_DETECTION_ONLY, policy,
					tt.giveQuery)
				assert.Equal(t, http.StatusOK, status)
				assertLimitRule(t, log, tt.wantLimit,
					secpb.RuleBehavior_RULE_BEHAVIOR_LOG)
			})
		}
	}
}

// assertLimitRule log has an event of the behavior naming the rule of the
// limit, or none naming it.
func assertLimitRule(
	t *testing.T, log *eventLog, want bool, behavior secpb.RuleBehavior,
) {
	t.Helper()

	if !want {
		assert.NotContains(t, log.rules, int32(_queryLimitRule))
		return
	}

	assert.Equal(t, []int32{_queryLimitRule}, log.rules)
	assert.Equal(t, behavior, log.behavior)
}
