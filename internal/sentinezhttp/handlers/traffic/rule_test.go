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

package traffic

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	trafficrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/traffic/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/trafficrules"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// rule a chain entry: its action and whether it matches.
type rule struct {
	action *rulepb.TrafficAction
	match  bool
}

func TestEvaluate(t *testing.T) {
	first := newAction(t, _redirect, map[string]any{"location": "/a"})
	second := newAction(t, _redirect, map[string]any{"location": "/b"})
	route := newAction(t, _routeTo, map[string]any{"location": "/api"})
	header := newAction(t, _modifyHeader, map[string]any{"X-A": "1"})

	got, acts := evaluate(newTestContext(nil), chainOf([]rule{
		{route, true}, {second, false}, {first, true}, {second, true},
		{header, true},
	}), nil, nil)

	assert.Same(t, first, got, "the first matched redirect")
	assert.Equal(t, []*rulepb.TrafficAction{route}, acts,
		"the scan stops at the redirect")
}

func TestLoggedAction(t *testing.T) {
	redirectTo := newAction(t, _redirect, map[string]any{"location": "/a"})
	route := newAction(t, _routeTo, map[string]any{"location": "/api"})
	header := newAction(t, _modifyHeader, map[string]any{"X-A": "1"})

	tests := []struct {
		name         string
		giveRedirect *rulepb.TrafficAction
		giveActs     []*rulepb.TrafficAction
		want         rulepb.TrafficActionType
	}{
		{"redirect", redirectTo, []*rulepb.TrafficAction{route}, _redirect},
		{"first matched", nil, []*rulepb.TrafficAction{header, route},
			_modifyHeader},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				loggedAction(tt.giveRedirect, tt.giveActs))
		})
	}
}

func TestApplyActionsHeaders(t *testing.T) {
	ctx := newTestContext(nil)

	applyActions(ctx, []*rulepb.TrafficAction{
		newAction(t, _modifyHeader, map[string]any{
			"X-Tier": "gold", "X-Score": 7, "Bad Key": "x",
		}),
		newAction(t, _modifyHeader, map[string]any{"X-Tier": "silver"}),
	})

	assert.Equal(t, "gold", string(ctx.Header([]byte("X-Tier"))),
		"the higher priority rule wins")
	assert.Equal(t, "7", string(ctx.Header([]byte("X-Score"))))
	assert.Empty(t, ctx.Header([]byte("Bad Key")))
	assert.Equal(t, map[string]string{"X-Tier": "gold", "X-Score": "7"},
		econtext.Extra(ctx).GetSetHeaders(), "the egress log records them")
}

func TestApplyActionsRoute(t *testing.T) {
	ctx := newTestContext(nil)

	applyActions(ctx, []*rulepb.TrafficAction{
		newAction(t, _routeTo, map[string]any{"location": "/api"}),
		newAction(t, _routeTo, map[string]any{"location": "/local"}),
		newAction(t, _routeTo, nil),
	})

	assert.Equal(t, "/api", econtext.Extra(ctx).GetRouteLocation())
}

func TestRedirect(t *testing.T) {
	tests := []struct {
		name         string
		giveParams   map[string]any
		wantStatus   int
		wantLocation string
	}{
		{"default status", map[string]any{"location": "/new"},
			http.StatusFound, "/new"},
		{"permanent", map[string]any{"location": "https://x.example/",
			"status": 301}, http.StatusMovedPermanently, "https://x.example/"},
		{"status as string", map[string]any{"location": "/new",
			"status": "307"}, http.StatusTemporaryRedirect, "/new"},
		{"not a redirect status", map[string]any{"location": "/new",
			"status": 200}, http.StatusFound, "/new"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := newTestContext(rec)

			err := redirect(ctx, newAction(t, _redirect, tt.giveParams))

			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantLocation, rec.Header().Get("Location"))
		})
	}
}

func TestHandleRedirects(t *testing.T) {
	tr, events := storeOf(t, &trafficrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _redirect, map[string]any{"location": "/b"}),
	})
	rec := httptest.NewRecorder()

	err := tr.Handle(newTestContext(rec), failNext(t))

	require.NoError(t, err)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/b", rec.Header().Get("Location"))

	require.Len(t, events.got, 1)
	event := events.got[0]
	assert.Equal(t, _redirect, event.GetAction())
	assert.Equal(t, []string{"trule_1"}, event.GetMatchedTrafficruleIds())
	assert.Equal(t, "a.example.com", event.GetRequestDomain())
	assert.NotEmpty(t, event.GetId())
}

func TestHandleNoMatchLogsNothing(t *testing.T) {
	tr, events := storeOf(t, &trafficrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _redirect, map[string]any{"location": "/b"}),
		Expr:   noMatchExpr(),
	})
	called := false

	err := tr.Handle(newTestContext(nil),
		chains.HandlerFunc(func(szhttp.Context) error {
			called = true
			return nil
		}))

	require.NoError(t, err)
	assert.True(t, called)
	assert.Empty(t, events.got)
}

func TestHandleRoutesOn(t *testing.T) {
	tr, events := storeOf(t, &trafficrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _routeTo, map[string]any{"location": "/api"}),
	})
	ctx := newTestContext(nil)
	called := false

	err := tr.Handle(ctx, chains.HandlerFunc(func(szhttp.Context) error {
		called = true
		return nil
	}))

	require.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, "/api", econtext.Extra(ctx).GetRouteLocation())
	require.Len(t, events.got, 1)
	assert.Equal(t, _routeTo, events.got[0].GetAction())
}

// storeOf a TrafficRule running the active rule r for every request of
// the namespace of newTestContext, and the events it logs.
func storeOf(
	t *testing.T, r *trafficrulepb.TrafficRule,
) (*TrafficRule, *eventRecorder) {
	t.Helper()

	r.Status = typepb.Status_STATUS_ACTIVE
	chain, err := trafficrules.Build([]*trafficrulepb.TrafficRule{r})
	require.NoError(t, err)

	store := trafficrules.New()
	store.Swap("", chain)

	events := &eventRecorder{}
	log := szlog.NewLogCloser("test",
		typepb.LogType_LOG_TYPE_TRAFFICRULE, szlog.LevelInfo,
		szlog.WithEventExporter(events))

	return &TrafficRule{store: store, log: log}, events
}

// eventRecorder a szlog.EventExporter keeping a copy of each event.
type eventRecorder struct {
	got []*trafficrulepb.TrafficRuleEvent
}

func (r *eventRecorder) Export(
	_ typepb.LogType, _ szlog.Level, _ string, event proto.Message,
) {
	e, ok := proto.Clone(event).(*trafficrulepb.TrafficRuleEvent)
	if ok {
		r.got = append(r.got, e)
	}
}

func chainOf(rules []rule) []trafficrules.Entry {
	chain := make([]trafficrules.Entry, 0, len(rules))
	for _, r := range rules {
		chain = append(chain, trafficrules.Entry{
			Eval: func(szhttp.Request, *rulepb.MatchedRules) bool {
				return r.match
			},
			Rule: &trafficrulepb.TrafficRule{Action: r.action},
		})
	}

	return chain
}

func newAction(
	t *testing.T, typ rulepb.TrafficActionType, params map[string]any,
) *rulepb.TrafficAction {
	t.Helper()

	s, err := structpb.NewStruct(params)
	require.NoError(t, err)

	return &rulepb.TrafficAction{Type: typ, Params: s}
}

func newTestContext(rec http.ResponseWriter) szhttp.Context {
	if rec == nil {
		rec = httptest.NewRecorder()
	}

	req := httptest.NewRequest(http.MethodGet, "https://a.example.com/",
		nil)

	return httpx.NewContext(req, rec, szhttp.TrustedProxies{})
}

func failNext(t *testing.T) chains.Handler {
	return chains.HandlerFunc(func(szhttp.Context) error {
		t.Error("next called")
		return nil
	})
}

// noMatchExpr matches the POST requests only: none of newTestContext.
func noMatchExpr() *rulepb.Expression {
	method := &rulepb.Rule{
		Condition: &rulepb.Condition{
			Source:   rulepb.FieldSource_FIELD_SOURCE_METHOD,
			Operator: rulepb.Operator_OPERATOR_EQ,
			Value:    structpb.NewStringValue(http.MethodPost),
		},
	}

	return &rulepb.Expression{OrCondition: []*rulepb.AndCondition{
		{Rules: []*rulepb.Rule{method}},
	}}
}
