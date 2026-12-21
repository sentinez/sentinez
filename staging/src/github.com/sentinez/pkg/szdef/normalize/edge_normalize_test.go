// Copyright 2025 Duc-Hung Ho.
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

package normalize

import (
	"strings"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestNormalizeEdgeSettingRuleIdFilled(t *testing.T) {
	// from proxy.yaml: no id
	rule := &secpb.SecRule{}
	normalizeSecRule(rule)

	assert.NotEmpty(t, rule.GetId())
}

func TestNormalizeEdgeSettingRuleIdKept(t *testing.T) {
	// from the database
	rule := &secpb.SecRule{Id: "srule_1"}
	normalizeSecRule(rule)

	assert.Equal(t, "srule_1", rule.GetId())
}

func TestNormalizeEdgeSettingTrafficRuleIds(t *testing.T) {
	kept := &deliveryrulepb.TrafficRule{Id: "trule_1"}
	filled := &deliveryrulepb.TrafficRule{}
	edge := &edgepb.Setting{Delivery: &edgepb.Delivery{
		TrafficRules: []*deliveryrulepb.TrafficRule{kept, filled},
	}}

	NormalizeEdgeSetting(edge)

	assert.Equal(t, "trule_1", kept.GetId())
	assert.True(t, strings.HasPrefix(filled.GetId(), "trule_"),
		filled.GetId())
}

func TestNormalizeEdgeSettingResourceId(t *testing.T) {
	tests := []struct {
		name   string
		giveId string
		giveNs string
		wantId string
	}{
		{"kept", "rsrc_shop", "shop", "rsrc_shop"},
		{"derived", "", "Shop", ResourceId("shop")},
		{"no namespace", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := &edgepb.Resource{Id: tt.giveId, Namespace: tt.giveNs}
			st := &edgepb.Setting{
				Ingress: &edgepb.Ingress{Resource: srv},
			}
			NormalizeEdgeSetting(st)

			assert.Equal(t, tt.wantId, st.GetIngress().GetResource().GetId())
		})
	}
}

func TestResourceId(t *testing.T) {
	a, b := ResourceId("a"), ResourceId("b")

	assert.Equal(t, a, ResourceId("a"))
	assert.NotEqual(t, a, b)
	assert.Regexp(t, `^rsrc_[0-9a-f]{32}$`, a)
}

func TestNormalizeEdgeSettingLimiterNoId(t *testing.T) {
	lim := &secpb.RateLimit{}
	normalizeLimiter(lim)

	assert.NotEmpty(t, lim.GetId())
}

func TestNormalizeEdgeSettingLimiterDurations(t *testing.T) {
	// Durations are [timeWindow, timeout].
	tests := []struct {
		name string
		give [2]string
		want [2]string
	}{
		{
			name: "missing both uses default",
			want: [2]string{"5s", "5s"},
		},
		{
			name: "missing timeout only",
			give: [2]string{"1m", ""},
			want: [2]string{"1m", "5s"},
		},
		{
			name: "set values are kept",
			give: [2]string{"1m", "30s"},
			want: [2]string{"1m", "30s"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lim := &secpb.RateLimit{
				TimeWindow: tt.give[0],
				Timeout:    tt.give[1],
			}
			normalizeLimiter(lim)

			got := [2]string{lim.GetTimeWindow(), lim.GetTimeout()}
			if got != tt.want {
				t.Errorf("durations = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeEdgeSettingCDN(t *testing.T) {
	cdn := &deliveryrulepb.CDN{Rule: &deliveryrulepb.CDNRule{
		Id: "c1", Expr: exprOf(&secpb.Condition{Value: anyValue(t, 443)}),
	}}

	NormalizeEdgeSetting(&edgepb.Setting{
		Delivery: &edgepb.Delivery{Cdn: []*deliveryrulepb.CDN{cdn}},
	})

	cond := conditionOf(cdn.GetRule().GetExpr())
	assert.Equal(t, "c1", cdn.GetRule().GetId())
	assert.NotEmpty(t, cond.GetId())
	assert.Equal(t, "443", cond.GetValue().GetStringValue())
}

func TestStringValue(t *testing.T) {
	tests := []struct {
		name string
		give any
		want any
	}{
		{name: "string", give: "/api", want: "/api"},
		{name: "number", give: 443, want: "443"},
		{name: "float", give: 1.5, want: "1.5"},
		{name: "bool", give: true, want: "true"},
		{
			name: "list",
			give: []any{"GET", 1},
			want: []any{"GET", "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stringValue(anyValue(t, tt.give))
			assert.Equal(t, tt.want, got.AsInterface())
		})
	}
}

func TestStringValueNil(t *testing.T) {
	assert.Nil(t, stringValue(nil))
}

func TestResourceDomain(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"lower case", "shop.s6z.io.vn", "shop.s6z.io.vn"},
		{"upper case", "Shop.S6Z.io.vn", "shop.s6z.io.vn"},
		{"trailing dot", "shop.s6z.io.vn.", "shop.s6z.io.vn"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ResourceDomain(tt.give))
		})
	}
}

// A rule rebuilt from the database keeps its id and its conditions.
func TestNormalizeKeepsDatabaseRule(t *testing.T) {
	cond := &secpb.Condition{
		Id: "cond_1", Value: structpb.NewStringValue("POST"),
	}
	runtime := &secpb.SecRule{Id: "r1", Expr: exprOf(cond)}
	limiter := &secpb.RateLimit{Id: "r1", Expr: exprOf(cond)}
	setting := &edgepb.Setting{Security: &edgepb.Security{
		Secrules: []*secpb.SecRule{runtime},
		Limiters: []*secpb.RateLimit{limiter},
	}}

	NormalizeEdgeSetting(setting)

	sec := setting.GetSecurity()
	assert.Same(t, runtime, sec.GetSecrules()[0])
	assert.Equal(t, "r1", runtime.GetId())
	assert.Equal(t, "cond_1", cond.GetId())
	assert.Equal(t, "5s", sec.GetLimiters()[0].GetTimeWindow())
}

func exprOf(cond *secpb.Condition) *secpb.Expression {
	return &secpb.Expression{OrCondition: []*secpb.AndCondition{{
		Rules: []*secpb.Rule{{Condition: cond}},
	}}}
}

func conditionOf(expr *secpb.Expression) *secpb.Condition {
	return expr.GetOrCondition()[0].GetRules()[0].GetCondition()
}

func anyValue(t *testing.T, v any) *structpb.Value {
	t.Helper()

	val, err := structpb.NewValue(v)
	require.NoError(t, err)

	return val
}

// TestNormalizeAndConditions the conditions of the and groups get their id
// and string value like the ones of the or groups.
func TestNormalizeAndConditions(t *testing.T) {
	inAnd := &secpb.Condition{Value: anyValue(t, 1)}
	inOr := &secpb.Condition{Value: anyValue(t, 2)}
	rule := &secpb.SecRule{Expr: &secpb.Expression{
		OrCondition: []*secpb.AndCondition{{
			AndCondition: []*secpb.AndCondition{{
				Rules: []*secpb.Rule{{Condition: inAnd}},
				AndCondition: []*secpb.AndCondition{{
					OrCondition: []*secpb.AndCondition{
						{Rules: []*secpb.Rule{{Condition: inOr}}},
					},
				}},
			}},
		}},
	}}

	normalizeSecRule(rule)

	assert.NotEmpty(t, inAnd.GetId())
	assert.NotEmpty(t, inOr.GetId())
	assert.Equal(t, "1", inAnd.GetValue().GetStringValue())
	assert.Equal(t, "2", inOr.GetValue().GetStringValue())
}

func TestNormalizeWaitingRoomDurations(t *testing.T) {
	tests := []struct {
		name string
		give *deliveryrulepb.WaitingRoomRule
		want [2]string
	}{
		{
			name: "defaults",
			give: &deliveryrulepb.WaitingRoomRule{},
			want: [2]string{"5m", "10s"},
		},
		{
			name: "kept",
			give: &deliveryrulepb.WaitingRoomRule{
				SessionDuration: "1m",
				RefreshInterval: "3s",
			},
			want: [2]string{"1m", "3s"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			NormalizeEdgeSetting(roomsSetting(tt.give))

			got := [2]string{tt.give.GetSessionDuration(),
				tt.give.GetRefreshInterval()}
			assert.Equal(t, tt.want, got)
		})
	}
}

func roomsSetting(rooms ...*deliveryrulepb.WaitingRoomRule) *edgepb.Setting {
	return &edgepb.Setting{
		Delivery: &edgepb.Delivery{WaitingRooms: rooms},
	}
}

// The id of a room of proxy.yaml is the same at every load, so that a
// reload keeps its queue, and differs from the one of another room.
func TestNormalizeWaitingRoomIdIsStable(t *testing.T) {
	first := &deliveryrulepb.WaitingRoomRule{Name: "shop"}
	again := &deliveryrulepb.WaitingRoomRule{Name: "shop"}
	other := &deliveryrulepb.WaitingRoomRule{}

	NormalizeEdgeSetting(roomsSetting(first, other))
	NormalizeEdgeSetting(roomsSetting(again))

	assert.True(t, strings.HasPrefix(first.GetId(), "wroom_"))
	assert.Equal(t, first.GetId(), again.GetId())
	assert.NotEqual(t, first.GetId(), other.GetId())
}

func TestNormalizeWaitingRoomKeepsItsId(t *testing.T) {
	room := &deliveryrulepb.WaitingRoomRule{Id: "wroom_db", Name: "shop"}

	NormalizeEdgeSetting(roomsSetting(room))

	assert.Equal(t, "wroom_db", room.GetId())
}

func TestNormalizeWaitingRoomNone(t *testing.T) {
	assert.NotPanics(t, func() {
		NormalizeEdgeSetting(&edgepb.Setting{
			Delivery: &edgepb.Delivery{},
		})
	})
}
