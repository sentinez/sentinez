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

package delivery

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/trafficrules"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// rule a chain entry: its action and whether it matches.
type rule struct {
	action *secpb.TrafficAction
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
	assert.Equal(t, []*secpb.TrafficAction{route}, acts,
		"the scan stops at the redirect")
}

func TestLoggedAction(t *testing.T) {
	redirectTo := newAction(t, _redirect, map[string]any{"location": "/a"})
	route := newAction(t, _routeTo, map[string]any{"location": "/api"})
	header := newAction(t, _modifyHeader, map[string]any{"X-A": "1"})

	tests := []struct {
		name         string
		giveRedirect *secpb.TrafficAction
		giveActs     []*secpb.TrafficAction
		want         secpb.TrafficActionType
	}{
		{"redirect", redirectTo, []*secpb.TrafficAction{route}, _redirect},
		{"first matched", nil, []*secpb.TrafficAction{header, route},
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

	applyActions(ctx, []*secpb.TrafficAction{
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

	applyActions(ctx, []*secpb.TrafficAction{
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
	rec := httptest.NewRecorder()
	tr, events, ctx := trafficOf(t, &deliveryrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _redirect, map[string]any{"location": "/b"}),
	}, rec)

	err := tr.Handle(ctx, failNext(t))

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
	tr, events, ctx := trafficOf(t, &deliveryrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _redirect, map[string]any{"location": "/b"}),
		Expr:   noMatchExpr(),
	}, nil)
	called := false

	err := tr.Handle(ctx,
		chains.HandlerFunc(func(szhttp.Context) error {
			called = true
			return nil
		}))

	require.NoError(t, err)
	assert.True(t, called)
	assert.Empty(t, events.got)
}

func TestHandleRoutesOn(t *testing.T) {
	tr, events, ctx := trafficOf(t, &deliveryrulepb.TrafficRule{
		Id:     "trule_1",
		Action: newAction(t, _routeTo, map[string]any{"location": "/api"}),
	}, nil)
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

// trafficOf a TrafficRule, the events it logs, and a request of a Space
// running the active rule r, answered into rec.
func trafficOf(
	t *testing.T, r *deliveryrulepb.TrafficRule,
	rec *httptest.ResponseRecorder,
) (*TrafficRule, *eventRecorder[*deliveryrulepb.TrafficRuleEvent],
	szhttp.Context) {
	t.Helper()

	r.Status = typepb.Status_STATUS_ACTIVE
	chain, err := trafficrules.Build([]*deliveryrulepb.TrafficRule{r})
	require.NoError(t, err)

	ctx := newTestContext(rec)
	ctx.SetScope(&space.Space{TrafficRules: chain})

	events := &eventRecorder[*deliveryrulepb.TrafficRuleEvent]{}
	log := szlog.NewLogCloser("test",
		typepb.LogType_LOG_TYPE_TRAFFICRULE, szlog.LevelInfo,
		szlog.WithEventExporter(events))

	return &TrafficRule{log: log}, events, ctx
}

// eventRecorder a szlog.EventExporter keeping a copy of each event of
// type E.
type eventRecorder[E proto.Message] struct {
	got []E
}

func (r *eventRecorder[E]) Export(
	_ typepb.LogType, _ szlog.Level, _ string, event proto.Message,
) {
	e, ok := proto.Clone(event).(E)
	if ok {
		r.got = append(r.got, e)
	}
}

func chainOf(rules []rule) []trafficrules.Entry {
	chain := make([]trafficrules.Entry, 0, len(rules))
	for _, r := range rules {
		chain = append(chain, trafficrules.Entry{
			Eval: func(szhttp.Request, *secpb.MatchedRules) bool {
				return r.match
			},
			Rule: &deliveryrulepb.TrafficRule{Action: r.action},
		})
	}

	return chain
}

func newAction(
	t *testing.T, typ secpb.TrafficActionType, params map[string]any,
) *secpb.TrafficAction {
	t.Helper()

	s, err := structpb.NewStruct(params)
	require.NoError(t, err)

	return &secpb.TrafficAction{Type: typ, Params: s}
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
func noMatchExpr() *secpb.Expression {
	method := &secpb.Rule{
		Condition: &secpb.Condition{
			Source:   secpb.FieldSource_FIELD_SOURCE_METHOD,
			Operator: secpb.Operator_OPERATOR_EQ,
			Value:    structpb.NewStringValue(http.MethodPost),
		},
	}

	return &secpb.Expression{OrCondition: []*secpb.AndCondition{
		{Rules: []*secpb.Rule{method}},
	}}
}
