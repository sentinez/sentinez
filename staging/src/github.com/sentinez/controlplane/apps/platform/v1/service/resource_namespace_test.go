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

package platformsvc

import (
	"testing"

	"github.com/sentinez/common/szerror"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// holding a repo whose namespace ns is held by the resources of ids.
func holding(repo *resourcemock.MockIResource, ns string, ids ...string) {
	held := make([]*platformpb.Resource, 0, len(ids))
	for _, id := range ids {
		held = append(held, &platformpb.Resource{Id: id, Namespace: ns})
	}

	repo.EXPECT().List(mock.Anything, &platformpb.ListResourceRequest{
		ResourceNamespace: ns,
	}).Return(&platformpb.ListResourceResponse{Resources: held}, nil)
}

// namespaceUpdate the update of the namespace of _resourceId to ns.
func namespaceUpdate(ns string) *platformpb.UpdateResourceRequest {
	return &platformpb.UpdateResourceRequest{
		Id:         _resourceId,
		Resource:   &platformpb.Resource{Namespace: ns},
		UpdateMask: maskOf(platformpb.Resource_Namespace),
	}
}

func TestUpdateResourceSetsNamespaceOnce(t *testing.T) {
	want := storedResource()
	want.Namespace = "shop"
	repo := resourcesWith(t, want, []string{platformpb.Resource_Namespace})
	holding(repo, "shop")
	domainHeld(repo, want.GetDomain(), want.GetId())

	_, err := New(nil, repo, nil, nil, nil).UpdateResource(asAdmin(t),
		namespaceUpdate("Shop"))

	require.NoError(t, err)
}

// namespaceStored a repo holding storedResource with namespace ns.
func namespaceStored(t *testing.T, ns string) *resourcemock.MockIResource {
	t.Helper()

	stored := storedResource()
	stored.Namespace = ns
	repo := resourcemock.NewMockIResource(t)
	repo.EXPECT().Get(mock.Anything, _resourceId).Return(stored, nil)

	return repo
}

func TestUpdateResourceKeepsNamespaceOnceSet(t *testing.T) {
	repo := namespaceStored(t, "shop")

	_, err := New(nil, repo, nil, nil, nil).UpdateResource(asAdmin(t),
		namespaceUpdate("other"))

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestUpdateResourceRefusesTakenNamespace(t *testing.T) {
	repo := namespaceStored(t, "")
	holding(repo, "other", "rsrc_other")

	_, err := New(nil, repo, nil, nil, nil).UpdateResource(asAdmin(t),
		namespaceUpdate("other"))

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestCreateResourceAtNamespaceOnly(t *testing.T) {
	repo := resourcemock.NewMockIResource(t)
	holding(repo, "shop")
	repo.EXPECT().Create(mock.Anything, mock.MatchedBy(
		func(rsc *platformpb.Resource) bool {
			// the internal domain needs no certificate of the resource
			return rsc.GetNamespace() == "shop" && rsc.GetDomain() == "" &&
				rsc.GetStatus() == typepb.Status_STATUS_ACTIVE
		})).Return(&platformpb.Resource{Id: _resourceId}, nil)

	_, err := New(nil, repo, nil, nil, nil).CreateResource(asAdmin(t),
		&platformpb.CreateResourceRequest{
			TenantId: _tenantId,
			Status:   typepb.Status_STATUS_ACTIVE,
			Resource: &edgepb.Resource{
				Name: "shop", Namespace: "shop",
				TlsMode: edgepb.TlsMode_TLS_MODE_TERMINATE,
			},
		})

	require.NoError(t, err)
}

func TestByDomainOrNamespace(t *testing.T) {
	tests := []struct {
		name string
		give string
		want *platformpb.ListResourceRequest
	}{
		{"namespace", "Shop", &platformpb.ListResourceRequest{
			ResourceNamespace: "shop"}},
		{"domain", "Shop.Example.com", &platformpb.ListResourceRequest{
			ResourceDomain: "shop.example.com"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, byDomainOrNamespace(tt.give))
		})
	}
}

// TestCreateResourceRaceIsAlreadyExists checks that a namespace claimed
// between the check and the insert, which the unique index refuses, is
// reported as AlreadyExists.
func TestCreateResourceRaceIsAlreadyExists(t *testing.T) {
	repo := resourcemock.NewMockIResource(t)
	holding(repo, "shop")
	repo.EXPECT().Create(mock.Anything, mock.Anything).
		Return(nil, szerror.ErrAlreadyExists)

	_, err := New(nil, repo, nil, nil, nil).CreateResource(asAdmin(t),
		&platformpb.CreateResourceRequest{
			TenantId: _tenantId,
			Status:   typepb.Status_STATUS_ACTIVE,
			Resource: &edgepb.Resource{Name: "shop", Namespace: "shop"},
		})

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}
