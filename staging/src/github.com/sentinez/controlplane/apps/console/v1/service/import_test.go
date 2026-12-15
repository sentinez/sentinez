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

package consolesvc

import (
	"errors"
	"testing"

	resourcemock "github.com/sentinez/controlplane/apps/console/v1/repos/resources/mock"
	tenantmock "github.com/sentinez/controlplane/apps/console/v1/repos/tenants/mock"
	"github.com/sentinez/pkg/szstorage/dbx/dbxtest"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var (
	_importServer = &edgepb.Resource{
		Name: "badcheese", Id: "rsrc_shop",
		Domain: "badcheese.s6z.io.vn",
	}
	_importTenant = &consolepb.Tenant{
		Id: _tenantId, Name: "admin", Plan: typepb.Plan_PLAN_PRO,
	}
)

// importTenants expects _importTenant to be upserted.
func importTenants(t *testing.T) *tenantmock.MockITenant {
	t.Helper()

	repo := tenantmock.NewMockITenant(t)
	repo.EXPECT().Upsert(_inTx, _importTenant).Return(nil)

	return repo
}

// _importTraffic the traffic control of the imported proxy.yaml.
var _importTraffic = &edgepb.TrafficControl{
	WaitingRoom: &edgepb.WaitingRoom{
		Status:        typepb.Status_STATUS_ACTIVE,
		MaxConcurrent: 100,
	},
}

func TestImportResource(t *testing.T) {
	tx := &dbxtest.Recorder{}

	want := &consolepb.Resource{
		Id: "rsrc_shop", TenantId: _tenantId,
		Name: "badcheese", Domain: "badcheese.s6z.io.vn",
		Status:         typepb.Status_STATUS_ACTIVE,
		TrafficControl: _importTraffic,
	}
	resources := resourcemock.NewMockIResource(t)
	domainHeld(resources, want.GetDomain(), want.GetId())
	resources.EXPECT().Upsert(_inTx, want).Return(nil)

	err := New(tx, resources, nil, importTenants(t), nil).ImportResource(
		t.Context(), _importTenant, _importServer, _importTraffic)

	require.NoError(t, err)
	assert.Equal(t, 1, tx.Committed)
}

func TestImportResourceRollsBackWhenResourceFails(t *testing.T) {
	tx := &dbxtest.Recorder{}

	resources := resourcemock.NewMockIResource(t)
	domainHeld(resources, _importServer.GetDomain())
	resources.EXPECT().Upsert(_inTx, mock.Anything).
		Return(errors.New("insert resource"))

	err := New(tx, resources, nil, importTenants(t), nil).ImportResource(
		t.Context(), _importTenant, _importServer, nil)

	require.Error(t, err)
	assert.Equal(t, 1, tx.RolledBack)
}

func TestImportResourceWithoutNamespace(t *testing.T) {
	srv := &edgepb.Resource{Name: "badcheese", Id: "rsrc_shop"}

	err := New(nil, nil, nil, nil, nil).ImportResource(
		t.Context(), _importTenant, srv, nil)

	assert.ErrorIs(t, err, errNoNamespace)
}
