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

package deliverysvc

import (
	"context"
	"testing"

	deliveryrepos "github.com/sentinez/controlplane/apps/delivery/v1/repos"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_redirect     = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
	_routeTo      = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO
	_modifyHeader = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER
)

var _owner = &typepb.Owner{TenantId: "tnt_a", ResourceId: "rsrc_a"}

// fakeRepo keeps the rules in memory; the methods it lacks panic
// through the nil interface.
type fakeRepo struct {
	deliveryrepos.ITrafficRule

	stored  []*deliverypb.TrafficRule
	created []*deliverypb.TrafficRule
	updated []*deliverypb.TrafficRule
}

func (f *fakeRepo) List(context.Context, *deliverypb.ListTrafficRulesRequest,
) ([]*deliverypb.TrafficRule, int64, error) {
	return f.stored, int64(len(f.stored)), nil
}

func (f *fakeRepo) Create(_ context.Context,
	m *deliverypb.TrafficRule) (*deliverypb.TrafficRule, error) {
	f.created = append(f.created, m)
	return m, nil
}

func (f *fakeRepo) Update(_ context.Context, m *deliverypb.TrafficRule,
	_ []string) error {
	f.updated = append(f.updated, m)
	return nil
}

func paramsOf(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()

	params, err := structpb.NewStruct(m)
	require.NoError(t, err)

	return params
}

func TestValidateTrafficRule(t *testing.T) {
	tests := []struct {
		name       string
		giveAction secpb.TrafficActionType
		giveParams map[string]any
		wantErr    bool
	}{
		{"redirect", _redirect, map[string]any{"location": "/docs"}, false},
		{"route to", _routeTo, map[string]any{"location": "/v2"}, false},
		{"header", _modifyHeader, map[string]any{"x-a": "1"}, false},
		{"no location", _redirect, nil, true},
		{"route no location", _routeTo, map[string]any{}, true},
		{"two lines", _redirect, map[string]any{"location": "/a\r\nb"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTrafficRule(&deliverypb.TrafficRule{
				Action:       tt.giveAction,
				ActionParams: paramsOf(t, tt.giveParams),
			})

			assert.Equal(t, tt.wantErr, err != nil, "%v", err)
		})
	}
}

func TestValidateTrafficRuleNil(t *testing.T) {
	require.Error(t, validateTrafficRule(nil))
}

func edgeRule(t *testing.T, name string) *deliveryrulepb.TrafficRule {
	t.Helper()

	return &deliveryrulepb.TrafficRule{
		Id:       "trule_edge",
		Name:     name,
		Status:   typepb.Status_STATUS_ACTIVE,
		Priority: 3,
		Action: &secpb.TrafficAction{
			Type:   _redirect,
			Params: paramsOf(t, map[string]any{"location": "/docs"}),
		},
	}
}

func TestImportTrafficRulesCreates(t *testing.T) {
	repo := &fakeRepo{}
	srv := New(Repos{TrafficRule: repo}, nil)

	err := srv.importTrafficRules(t.Context(), _owner,
		[]*deliveryrulepb.TrafficRule{edgeRule(t, "docs")})

	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	got := repo.created[0]
	assert.Equal(t, _owner, got.GetOwner())
	assert.Equal(t, "docs", got.GetName())
	assert.Equal(t, _redirect, got.GetAction())
	assert.Equal(t, "/docs",
		got.GetActionParams().GetFields()["location"].GetStringValue())
	assert.Equal(t, int32(3), got.GetPriority())
	assert.Empty(t, repo.updated)
}

func TestImportTrafficRulesUpdatesByName(t *testing.T) {
	repo := &fakeRepo{stored: []*deliverypb.TrafficRule{
		{Id: "trule_stored", Name: "docs"},
	}}
	srv := New(Repos{TrafficRule: repo}, nil)

	err := srv.importTrafficRules(t.Context(), _owner,
		[]*deliveryrulepb.TrafficRule{edgeRule(t, "docs")})

	require.NoError(t, err)
	require.Len(t, repo.updated, 1)
	assert.Equal(t, "trule_stored", repo.updated[0].GetId())
	assert.Empty(t, repo.created)
}

func TestImportTrafficRulesInvalid(t *testing.T) {
	invalid := edgeRule(t, "docs")
	invalid.Action.Params = nil

	tests := []struct {
		name     string
		giveRule *deliveryrulepb.TrafficRule
	}{
		{"unnamed", edgeRule(t, "")},
		{"no location", invalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}

			srv := New(Repos{TrafficRule: repo}, nil)
			err := srv.importTrafficRules(t.Context(), _owner,
				[]*deliveryrulepb.TrafficRule{tt.giveRule})

			require.Error(t, err)
			assert.Empty(t, repo.created)
		})
	}
}
