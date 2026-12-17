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

// fakeCDNRepo keeps the CDN rules in memory; the methods it lacks panic
// through the nil interface.
type fakeCDNRepo struct {
	deliveryrepos.ICDNRule

	stored  []*deliverypb.CDNRule
	created []*deliverypb.CDNRule
	updated []*deliverypb.CDNRule
}

func (f *fakeCDNRepo) List(context.Context, *deliverypb.ListCDNRulesRequest,
) ([]*deliverypb.CDNRule, int64, error) {
	return f.stored, int64(len(f.stored)), nil
}

func (f *fakeCDNRepo) Create(_ context.Context,
	m *deliverypb.CDNRule) (*deliverypb.CDNRule, error) {
	f.created = append(f.created, m)
	return m, nil
}

func (f *fakeCDNRepo) Update(_ context.Context, m *deliverypb.CDNRule,
	_ []string) error {
	f.updated = append(f.updated, m)
	return nil
}

func edgeCDN(name string) []*deliveryrulepb.CDN {
	return []*deliveryrulepb.CDN{{Rule: &deliveryrulepb.CDNRule{
		Name:     name,
		Status:   typepb.Status_STATUS_ACTIVE,
		Priority: 2,
	}}}
}

func TestValidateCDNRuleNil(t *testing.T) {
	require.Error(t, validateCDNRule(nil))
}

func TestImportCDNRulesCreates(t *testing.T) {
	repo := &fakeCDNRepo{}

	err := New(Repos{CDNRule: repo}, nil).importCDNRules(t.Context(), _owner,
		edgeCDN("static"))

	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	got := repo.created[0]
	assert.Equal(t, _owner, got.GetOwner())
	assert.Equal(t, "static", got.GetName())
	assert.Equal(t, typepb.Status_STATUS_ACTIVE, got.GetStatus())
	assert.Equal(t, int32(2), got.GetPriority())
	assert.Empty(t, repo.updated)
}

func TestImportCDNRulesUpdatesByName(t *testing.T) {
	repo := &fakeCDNRepo{stored: []*deliverypb.CDNRule{
		{Id: "cdnr_stored", Name: "static"},
	}}

	err := New(Repos{CDNRule: repo}, nil).importCDNRules(t.Context(), _owner,
		edgeCDN("static"))

	require.NoError(t, err)
	require.Len(t, repo.updated, 1)
	assert.Equal(t, "cdnr_stored", repo.updated[0].GetId())
	assert.Empty(t, repo.created)
}

func TestImportCDNRulesUnnamed(t *testing.T) {
	repo := &fakeCDNRepo{}

	err := New(Repos{CDNRule: repo}, nil).importCDNRules(t.Context(), _owner,
		edgeCDN(""))

	require.Error(t, err)
	assert.Empty(t, repo.created)
}
