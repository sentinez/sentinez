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

package trafficrules

import (
	"testing"

	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const _active = typepb.Status_STATUS_ACTIVE

func ruleOf(id string, status typepb.Status, priority int32,
) *deliveryrulepb.TrafficRule {
	return &deliveryrulepb.TrafficRule{
		Id:       id,
		Name:     id,
		Status:   status,
		Priority: priority,
		Action: &secpb.TrafficAction{
			Type: secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO,
		},
	}
}

func idsOf(chain []Entry) []string {
	var ids []string
	for _, e := range chain {
		ids = append(ids, e.Rule.GetId())
	}

	return ids
}

func TestBuildOrdersActiveRules(t *testing.T) {
	chain, err := Build([]*deliveryrulepb.TrafficRule{
		ruleOf("low", _active, 1),
		ruleOf("off", typepb.Status_STATUS_DISABLE, 9),
		ruleOf("high", _active, 5),
		ruleOf("low2", _active, 1),
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"high", "low", "low2"}, idsOf(chain))
}

func TestBuildRejectsNoAction(t *testing.T) {
	r := ruleOf("bad", _active, 1)
	r.Action = nil

	_, err := Build([]*deliveryrulepb.TrafficRule{r})

	require.ErrorIs(t, err, errNoAction)
}

func TestSwap(t *testing.T) {
	store := New()
	chain, err := Build([]*deliveryrulepb.TrafficRule{ruleOf("a", _active, 1)})
	require.NoError(t, err)

	store.Swap("ns", chain)
	assert.Equal(t, []string{"a"}, idsOf(store.Load("ns")))

	store.Swap("ns", nil)
	assert.Empty(t, store.Load("ns"))
}

func TestBuildSkipsUnusableRedirect(t *testing.T) {
	tests := []struct {
		name         string
		giveLocation any
	}{
		{"no location", nil},
		{"header injection", "/a\r\nX: y"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err := structpb.NewStruct(map[string]any{
				ParamLocation: tt.giveLocation,
			})
			require.NoError(t, err)

			r := ruleOf("bad", _active, 1)
			r.Action = &secpb.TrafficAction{
				Type:   secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT,
				Params: params,
			}

			chain, err := Build([]*deliveryrulepb.TrafficRule{r})

			require.NoError(t, err)
			assert.Empty(t, chain)
		})
	}
}

// TestActionKey two actions have the same key when they make the same of a
// request.
func TestActionKey(t *testing.T) {
	const (
		header = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER
		route  = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO
	)

	key := func(typ secpb.TrafficActionType, params map[string]any) string {
		p, err := structpb.NewStruct(params)
		require.NoError(t, err)

		return string(actionKey(
			&secpb.TrafficAction{Type: typ, Params: p}))
	}
	base := key(header, map[string]any{"X-A": "1", "X-B": "2"})

	assert.Equal(t, base, key(header, map[string]any{"X-B": 2, "X-A": 1}))

	for name, other := range map[string]string{
		"value":  key(header, map[string]any{"X-A": "1", "X-B": "3"}),
		"name":   key(header, map[string]any{"X-A": "1", "X-C": "2"}),
		"joined": key(header, map[string]any{"X-A": "1X-B2"}),
		"type":   key(route, map[string]any{"X-A": "1", "X-B": "2"}),
		"none":   key(header, nil),
	} {
		assert.NotEqual(t, base, other, name)
	}
}
