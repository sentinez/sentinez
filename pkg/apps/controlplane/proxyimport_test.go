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

package controlplane

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/sentinez/pkg/sznormalize"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTenant records the imported resource.
type fakeTenant struct {
	err      error
	tenant   *consolepb.Tenant
	resource *edgepb.Resource
	room     *edgepb.WaitingRoom
}

func (f *fakeTenant) ImportResource(_ context.Context, tenant *consolepb.Tenant,
	srv *edgepb.Resource, room *edgepb.WaitingRoom) error {
	f.tenant, f.resource, f.room = tenant, srv, room
	return f.err
}

type fakeSecurity struct {
	owner *typepb.Owner
	name  string
	sec   *edgepb.Security
}

func (f *fakeSecurity) ImportSecurity(_ context.Context,
	owner *typepb.Owner, name string, sec *edgepb.Security) error {
	f.owner, f.name, f.sec = owner, name, sec
	return nil
}

type fakeDelivery struct {
	owner *typepb.Owner
	rules []*deliveryrulepb.TrafficRule
}

func (f *fakeDelivery) ImportTrafficRules(_ context.Context,
	owner *typepb.Owner, rules []*deliveryrulepb.TrafficRule) error {
	f.owner, f.rules = owner, rules
	return nil
}

// readProxy returns the proxy.yaml the edge ships with.
func readProxy(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile("../../../cmd/szedge/v1/proxy.yaml")
	require.NoError(t, err)
	return data
}

func TestStoreProxy(t *testing.T) {
	tenant, security, delivery := &fakeTenant{}, &fakeSecurity{},
		&fakeDelivery{}

	err := storeProxy(t.Context(), readProxy(t),
		importers{
			console: tenant, security: security, delivery: delivery,
		})

	require.NoError(t, err)
	assert.Equal(t, "tnt_default_admin", tenant.tenant.GetId())
	assert.Equal(t, "admin", tenant.tenant.GetName())
	assert.Equal(t, typepb.Plan_PLAN_PRO, tenant.tenant.GetPlan())
	assert.Equal(t, "badcheese", tenant.resource.GetName())
	assert.Equal(t, "badcheese.is.s6z.io.vn",
		tenant.resource.GetDomain())
	assert.Equal(t, "rsrc_default", tenant.resource.GetId())
	assert.Equal(t, "badcheese", security.name)
	assert.Equal(t, &typepb.Owner{
		TenantId: "tnt_default_admin", ResourceId: "rsrc_default",
	}, security.owner)
	require.NotEmpty(t, security.sec.GetSecrules())
	assert.NotNil(t, security.sec.GetSecrules()[0].GetIngress())
	assert.NotNil(t, security.sec.GetLimiters()[0].GetIngress())
	assert.Equal(t, security.owner, delivery.owner)
	require.NotEmpty(t, delivery.rules)
	assert.NotNil(t, tenant.room, "the waiting room goes with the resource")
}

func TestStoreProxyDefaults(t *testing.T) {
	tenant := &fakeTenant{}

	data := []byte("setting: {ingress: {resource: {name: a}}}")
	err := storeProxy(t.Context(), data,
		importers{
			console: tenant, security: &fakeSecurity{},
			delivery: &fakeDelivery{},
		})

	require.NoError(t, err)
	assert.Equal(t, &consolepb.Tenant{
		Id: defaults.TenantId, Name: defaults.TenantId,
	}, tenant.tenant)
	assert.Equal(t, defaults.ResourceId, tenant.resource.GetId())
}

func TestStoreProxyDerivedResourceId(t *testing.T) {
	tenant := &fakeTenant{}

	data := []byte("setting: {ingress: {resource: {namespace: shop}}}")
	err := storeProxy(t.Context(), data,
		importers{
			console: tenant, security: &fakeSecurity{},
			delivery: &fakeDelivery{},
		})

	require.NoError(t, err)
	assert.Equal(t, sznormalize.ResourceId("shop"), tenant.resource.GetId())
}

func TestStoreProxyErrors(t *testing.T) {
	tests := []struct {
		name       string
		giveData   []byte
		giveTenant *fakeTenant
	}{
		{"no setting", []byte("other: 1"), &fakeTenant{}},
		{"bad yaml", []byte("setting: ["), &fakeTenant{}},
		{"no resource", []byte("setting: {metadata: {}}"), &fakeTenant{}},
		{"tenant fails", []byte("setting: {ingress: {resource: {name: a}}}"),
			&fakeTenant{err: errors.New("db down")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			security := &fakeSecurity{}

			err := storeProxy(t.Context(), tt.giveData,
				importers{
					console: tt.giveTenant, security: security,
					delivery: &fakeDelivery{},
				})

			require.Error(t, err)
			assert.Nil(t, security.owner)
		})
	}
}
