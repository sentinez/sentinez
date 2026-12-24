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

	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const _edgeDomain = "sentinez.test"

// domainHeld a repo whose custom domain is held by the resources of ids.
func domainHeld(repo *resourcemock.MockIResource, domain string,
	ids ...string) {
	held := make([]*platformpb.Resource, 0, len(ids))
	for _, id := range ids {
		held = append(held, &platformpb.Resource{Id: id, Domain: domain})
	}

	repo.EXPECT().List(mock.Anything, &platformpb.ListResourceRequest{
		ResourceDomain: domain,
	}).Return(&platformpb.ListResourceResponse{Resources: held}, nil)
}

// createAt the creation of a resource at namespace ns and domain.
func createAt(ns, domain string) *platformpb.CreateResourceRequest {
	return &platformpb.CreateResourceRequest{
		TenantId: _tenantId,
		Resource: &edgepb.Resource{
			Name: "shop", Namespace: ns, Domain: domain,
		},
	}
}

func TestCreateResourceRefusesTakenDomain(t *testing.T) {
	repo := resourcemock.NewMockIResource(t)
	holding(repo, "shop")
	domainHeld(repo, "shop.example.com", "rsrc_other")

	_, err := New(nil, repo, nil, nil, nil).CreateResource(asAdmin(t),
		createAt("shop", "Shop.Example.com"))

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestCreateResourceRefusesDomainUnderEdgeDomain(t *testing.T) {
	tests := []struct {
		name          string
		giveNamespace string
		giveDomain    string
	}{
		{"under it", "shop", "other." + _edgeDomain},
		{"nested", "shop", "a.other." + _edgeDomain},
		{"itself", "shop", _edgeDomain},
		{"under it, no namespace", "", "other." + _edgeDomain},
		{"nested, no namespace", "", "a.other." + _edgeDomain},
		{"itself, no namespace", "", _edgeDomain},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := resourcemock.NewMockIResource(t)
			if tt.giveNamespace != "" {
				holding(repo, tt.giveNamespace)
			}

			_, err := New(nil, repo, nil, nil, nil,
				WithEdgeDomain(_edgeDomain)).CreateResource(asAdmin(t),
				createAt(tt.giveNamespace, tt.giveDomain))

			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

func TestUpdateResourceRefusesTakenDomain(t *testing.T) {
	repo := resourcesWith(t, nil, nil)
	domainHeld(repo, "new.example.com", "rsrc_other")

	_, err := New(nil, repo, nil, nil, nil).UpdateResource(asAdmin(t),
		&platformpb.UpdateResourceRequest{
			Id:         _resourceId,
			Resource:   &platformpb.Resource{Domain: "new.example.com"},
			UpdateMask: maskOf(platformpb.Resource_Domain),
		})

	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

// TestUpdateResourceRefusesDomainUnderEdgeDomain checks a resource stored
// without a namespace.
func TestUpdateResourceRefusesDomainUnderEdgeDomain(t *testing.T) {
	repo := resourcesWith(t, nil, nil)

	_, err := New(nil, repo, nil, nil, nil, WithEdgeDomain(_edgeDomain)).
		UpdateResource(asAdmin(t), &platformpb.UpdateResourceRequest{
			Id:         _resourceId,
			Resource:   &platformpb.Resource{Domain: "other." + _edgeDomain},
			UpdateMask: maskOf(platformpb.Resource_Domain),
		})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// TestUpdateResourceMovesOffTheEdgeDomain checks the way out of a resource
// stored without a namespace, under the internal domain.
func TestUpdateResourceMovesOffTheEdgeDomain(t *testing.T) {
	stored := storedResource()
	stored.Domain = "shop." + _edgeDomain
	want := storedResource()
	want.Namespace, want.Domain = "shop", ""
	paths := []string{
		platformpb.Resource_Domain, platformpb.Resource_Namespace,
	}

	repo := resourcemock.NewMockIResource(t)
	repo.EXPECT().Get(mock.Anything, _resourceId).Return(stored, nil)
	repo.EXPECT().Update(mock.Anything, want, paths).Return(nil)
	holding(repo, "shop")

	_, err := New(nil, repo, nil, nil, certsOf(t),
		WithEdgeDomain(_edgeDomain)).UpdateResource(asAdmin(t),
		&platformpb.UpdateResourceRequest{
			Id:         _resourceId,
			Resource:   &platformpb.Resource{Namespace: "shop"},
			UpdateMask: maskOf(paths...),
		})

	assert.NoError(t, err)
}
