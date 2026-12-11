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

package consolesvc

import (
	"testing"
	"time"

	resourcemock "github.com/sentinez/controlplane/apps/console/v1/repos/resources/mock"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func maskOf(paths ...string) *fieldmaskpb.FieldMask {
	return &fieldmaskpb.FieldMask{Paths: paths}
}

// storedResource is the resource _resourceId of _tenantId, served at
// shop.example.com with one location.
func storedResource() *consolepb.Resource {
	return &consolepb.Resource{
		Id:        _resourceId,
		TenantId:  _tenantId,
		Name:      "shop",
		Domain:    "shop.example.com",
		Locations: []*edgepb.Location{{Location: "/"}},
		Status:    typepb.Status_STATUS_ACTIVE,
	}
}

// resourcesWith is a repo holding storedResource; it expects the update
// of want under paths when want is not nil.
func resourcesWith(t *testing.T, want *consolepb.Resource, paths []string,
) *resourcemock.MockIResource {
	t.Helper()

	repo := resourcemock.NewMockIResource(t)
	repo.EXPECT().Get(mock.Anything, _resourceId).
		Return(storedResource(), nil)

	if want != nil {
		repo.EXPECT().Update(mock.Anything, want, paths).Return(nil)
	}

	return repo
}

func TestUpdateResourceMask(t *testing.T) {
	want := storedResource()
	want.Locations = nil
	want.Status = typepb.Status_STATUS_DISABLE
	paths := []string{consolepb.Resource_Locations, consolepb.Resource_Status}

	svc := New(nil, resourcesWith(t, want, paths), nil, nil, nil)
	_, err := svc.UpdateResource(asAdmin(t), &consolepb.UpdateResourceRequest{
		Id: _resourceId,
		// the name is not in the mask, the locations are cleared
		Resource: &consolepb.Resource{
			Name: "other", Status: typepb.Status_STATUS_DISABLE,
		},
		UpdateMask: maskOf(paths...),
	})

	require.NoError(t, err)
}

func TestUpdateResourceImpliedMask(t *testing.T) {
	want := storedResource()
	want.Domain = "new.example.com"

	repo := resourcesWith(t, want, []string{consolepb.Resource_Domain})
	domainHeld(repo, want.GetDomain())
	svc := New(nil, repo, nil, nil,
		certsOf(t, serverFor(t, want.GetDomain())))
	svc.now = func() time.Time { return _now }
	_, err := svc.UpdateResource(asAdmin(t), &consolepb.UpdateResourceRequest{
		Id: _resourceId,
		// the edge matches the domain in lower case
		Resource: &consolepb.Resource{Domain: "New.Example.COM"},
	})

	require.NoError(t, err)
}

func TestUpdateResourceInvalidMask(t *testing.T) {
	tests := []struct {
		name      string
		givePaths []string
	}{
		{"field not updatable", []string{consolepb.Resource_TenantId}},
		{"domain cleared", []string{consolepb.Resource_Domain}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := New(nil, resourcesWith(t, nil, nil), nil, nil, nil)

			_, err := svc.UpdateResource(asAdmin(t),
				&consolepb.UpdateResourceRequest{
					Id:         _resourceId,
					Resource:   &consolepb.Resource{TenantId: "tnt_other"},
					UpdateMask: maskOf(tt.givePaths...),
				})

			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}
