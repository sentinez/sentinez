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
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRoomRepo keeps the waiting room rules in memory; the methods it
// lacks panic through the nil interface.
type fakeRoomRepo struct {
	deliveryrepos.IWaitingRoomRule

	stored  []*deliverypb.WaitingRoomRule
	created []*deliverypb.WaitingRoomRule
	updated []*deliverypb.WaitingRoomRule
}

func (f *fakeRoomRepo) List(context.Context,
	*deliverypb.ListWaitingRoomRulesRequest,
) ([]*deliverypb.WaitingRoomRule, int64, error) {
	return f.stored, int64(len(f.stored)), nil
}

func (f *fakeRoomRepo) Create(_ context.Context,
	m *deliverypb.WaitingRoomRule) (*deliverypb.WaitingRoomRule, error) {
	f.created = append(f.created, m)
	return m, nil
}

func (f *fakeRoomRepo) Update(_ context.Context,
	m *deliverypb.WaitingRoomRule, _ []string) error {
	f.updated = append(f.updated, m)
	return nil
}

func edgeRoom(name string) []*deliveryrulepb.WaitingRoomRule {
	return []*deliveryrulepb.WaitingRoomRule{{
		Name:            name,
		Status:          typepb.Status_STATUS_ACTIVE,
		Priority:        3,
		MaxConcurrent:   100,
		SessionDuration: "5m",
		Message:         "busy",
	}}
}

func TestValidateRoomRule(t *testing.T) {
	tests := []struct {
		name    string
		give    *deliverypb.WaitingRoomRule
		wantErr bool
	}{
		{"nil", nil, true},
		{"inactive without max", &deliverypb.WaitingRoomRule{}, false},
		{"active without max", &deliverypb.WaitingRoomRule{
			Status: typepb.Status_STATUS_ACTIVE,
		}, true},
		{"active", &deliverypb.WaitingRoomRule{
			Status:          typepb.Status_STATUS_ACTIVE,
			MaxConcurrent:   1,
			SessionDuration: "1m",
			RefreshInterval: "5s",
		}, false},
		{"bad duration", &deliverypb.WaitingRoomRule{
			SessionDuration: "soon",
		}, true},
		{"zero refresh", &deliverypb.WaitingRoomRule{
			RefreshInterval: "0s",
		}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRoomRule(tt.give)

			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
		})
	}
}

func TestImportRoomRulesCreates(t *testing.T) {
	repo := &fakeRoomRepo{}

	err := New(Repos{WaitingRoomRule: repo}, nil).importRoomRules(
		t.Context(), _owner, edgeRoom("shop"))

	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	got := repo.created[0]
	assert.Equal(t, _owner, got.GetOwner())
	assert.Equal(t, "shop", got.GetName())
	assert.Equal(t, int64(100), got.GetMaxConcurrent())
	assert.Equal(t, "5m", got.GetSessionDuration())
	assert.Equal(t, "busy", got.GetMessage())
	assert.Equal(t, int32(3), got.GetPriority())
	assert.Empty(t, repo.updated)
}

func TestImportRoomRulesUpdatesByName(t *testing.T) {
	repo := &fakeRoomRepo{stored: []*deliverypb.WaitingRoomRule{
		{Id: "wroom_stored", Name: "shop"},
	}}

	err := New(Repos{WaitingRoomRule: repo}, nil).importRoomRules(
		t.Context(), _owner, edgeRoom("shop"))

	require.NoError(t, err)
	require.Len(t, repo.updated, 1)
	assert.Equal(t, "wroom_stored", repo.updated[0].GetId())
	assert.Empty(t, repo.created)
}

func TestImportRoomRulesInvalid(t *testing.T) {
	repo := &fakeRoomRepo{}
	rooms := edgeRoom("shop")
	rooms[0].MaxConcurrent = 0

	err := New(Repos{WaitingRoomRule: repo}, nil).importRoomRules(
		t.Context(), _owner, rooms)

	require.Error(t, err)
	assert.Empty(t, repo.created)
}
