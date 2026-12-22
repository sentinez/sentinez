// Copyright 2025 Sentinéz Labs.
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
	"context"
	"testing"

	domainroutemock "github.com/sentinez/controlplane/apps/platform/v1/repos/domainroutes/mock"
	edgeclustermock "github.com/sentinez/controlplane/apps/platform/v1/repos/edgeclusters/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/pkg/szerror"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_clusterA = "ecl_a"
	_clusterB = "ecl_b"
	_naRegion = platformpb.EdgeRegion_EDGE_REGION_NA
)

// edgeRepos the mocks of an edge Service: clusters _clusterA and
// _clusterB exist, resource _resourceId belongs to _tenantId.
type edgeRepos struct {
	clusters  *edgeclustermock.MockIEdgeCluster
	routes    *domainroutemock.MockIDomainRoute
	resources *resourcemock.MockIResource
}

// edgeService is a Service for user_1, whose role in _tenantId is role.
func edgeService(t *testing.T, role typepb.Role) (*Service, edgeRepos) {
	t.Helper()

	repos := edgeRepos{
		clusters:  edgeclustermock.NewMockIEdgeCluster(t),
		routes:    domainroutemock.NewMockIDomainRoute(t),
		resources: resourcemock.NewMockIResource(t),
	}
	repos.clusters.EXPECT().Get(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, id string) (*platformpb.EdgeCluster, error) {
			if id != _clusterA && id != _clusterB {
				return nil, szerror.ErrNotFound
			}

			return &platformpb.EdgeCluster{Id: id}, nil
		}).Maybe()
	repos.resources.EXPECT().Get(mock.Anything, _resourceId).Return(
		&platformpb.Resource{Id: _resourceId, TenantId: _tenantId},
		nil).Maybe()

	svc := New(nil, repos.resources, memberships(t, "user_1", role), nil,
		nil, WithEdge(repos.clusters, repos.routes))

	return svc, repos
}

func newCluster() *platformpb.EdgeCluster {
	return &platformpb.EdgeCluster{Name: "us-east-1", Region: _naRegion}
}

func TestCreateEdgeClusterNeedsSuperAdmin(t *testing.T) {
	tests := []struct {
		name     string
		giveRole typepb.Role
		wantCode codes.Code
	}{
		{"super admin", typepb.Role_ROLE_SUPER_ADMIN, codes.OK},
		{"tenant admin", typepb.Role_ROLE_ADMIN, codes.PermissionDenied},
		{"leader", typepb.Role_ROLE_LEADER, codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repos := edgeService(t, tt.giveRole)
			repos.clusters.EXPECT().Create(mock.Anything, mock.Anything).
				Return(&platformpb.EdgeCluster{Id: _clusterA}, nil).Maybe()

			_, err := svc.CreateEdgeCluster(asUser(t, "user_1"),
				&platformpb.CreateEdgeClusterRequest{Cluster: newCluster()})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestCreateEdgeClusterAsAdminControlPlane(t *testing.T) {
	svc, repos := edgeService(t, typepb.Role_ROLE_MEMBER)
	repos.clusters.EXPECT().Create(mock.Anything, mock.MatchedBy(
		func(c *platformpb.EdgeCluster) bool {
			return c.GetStatus() ==
				platformpb.EdgeClusterStatus_EDGE_CLUSTER_STATUS_HEALTHY
		})).Return(&platformpb.EdgeCluster{Id: _clusterA}, nil)

	resp, err := svc.CreateEdgeCluster(asAdmin(t),
		&platformpb.CreateEdgeClusterRequest{Cluster: newCluster()})

	require.NoError(t, err)
	assert.Equal(t, _clusterA, resp.GetCluster().GetId())
}

func TestCreateEdgeClusterNeedsARegion(t *testing.T) {
	svc, _ := edgeService(t, typepb.Role_ROLE_SUPER_ADMIN)

	_, err := svc.CreateEdgeCluster(asUser(t, "user_1"),
		&platformpb.CreateEdgeClusterRequest{
			Cluster: &platformpb.EdgeCluster{Name: "us-east-1"},
		})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestDeleteEdgeClusterTargeted(t *testing.T) {
	svc, repos := edgeService(t, typepb.Role_ROLE_SUPER_ADMIN)
	repos.routes.EXPECT().CountTargeting(mock.Anything, _clusterA).
		Return(2, nil)

	_, err := svc.DeleteEdgeCluster(asUser(t, "user_1"),
		&platformpb.DeleteEdgeClusterRequest{Id: _clusterA})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestListEdgeClusterAsMember(t *testing.T) {
	svc, repos := edgeService(t, typepb.Role_ROLE_MEMBER)
	repos.clusters.EXPECT().List(mock.Anything, mock.Anything).Return(
		&platformpb.ListEdgeClusterResponse{
			Clusters: []*platformpb.EdgeCluster{{Id: _clusterA}},
		}, nil)

	resp, err := svc.ListEdgeCluster(asUser(t, "user_1"),
		&platformpb.ListEdgeClusterRequest{})

	require.NoError(t, err)
	assert.Len(t, resp.GetClusters(), 1)
}

func TestSetDomainRoute(t *testing.T) {
	svc, repos := edgeService(t, typepb.Role_ROLE_SUPER_ADMIN)
	repos.routes.EXPECT().Upsert(mock.Anything, mock.Anything).Return(nil)

	resp, err := svc.SetDomainRoute(asUser(t, "user_1"),
		&platformpb.SetDomainRouteRequest{
			ResourceId: _resourceId,
			Policy:     _weighted,
			Targets: []*platformpb.RouteTarget{
				{ClusterId: _clusterA, Weight: 70, Priority: 1},
				{ClusterId: _clusterB, Weight: 30},
			},
		})

	require.NoError(t, err)
	route := resp.GetRoute()
	assert.Equal(t, "edrt_1", route.GetId())
	assert.Equal(t, _tenantId, route.GetOwner().GetTenantId())
	assert.Zero(t, route.GetTargets()[0].GetPriority())
}

var _setDomainRouteRejects = []struct {
	name        string
	giveRole    typepb.Role
	givePolicy  platformpb.SteeringPolicy
	giveTargets []*platformpb.RouteTarget
	wantCode    codes.Code
}{
	{"a leader", typepb.Role_ROLE_LEADER, _weighted,
		[]*platformpb.RouteTarget{{ClusterId: _clusterA, Weight: 100}},
		codes.PermissionDenied},
	{"an unknown cluster", typepb.Role_ROLE_SUPER_ADMIN, _failover,
		[]*platformpb.RouteTarget{{ClusterId: "ecl_x", Priority: 1}},
		codes.NotFound},
	{"a cluster twice", typepb.Role_ROLE_SUPER_ADMIN, _failover,
		[]*platformpb.RouteTarget{
			{ClusterId: _clusterA, Priority: 1},
			{ClusterId: _clusterA, Priority: 2},
		}, codes.InvalidArgument},
	{"weights not 100", typepb.Role_ROLE_SUPER_ADMIN, _weighted,
		[]*platformpb.RouteTarget{{ClusterId: _clusterA, Weight: 60}},
		codes.InvalidArgument},
	{"priorities equal", typepb.Role_ROLE_SUPER_ADMIN, _failover,
		[]*platformpb.RouteTarget{
			{ClusterId: _clusterA, Priority: 1},
			{ClusterId: _clusterB, Priority: 1},
		}, codes.InvalidArgument},
}

func TestSetDomainRouteRejects(t *testing.T) {
	for _, tt := range _setDomainRouteRejects {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := edgeService(t, tt.giveRole)

			_, err := svc.SetDomainRoute(asUser(t, "user_1"),
				&platformpb.SetDomainRouteRequest{
					ResourceId: _resourceId,
					Policy:     tt.givePolicy,
					Targets:    tt.giveTargets,
				})

			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}

func TestListDomainRouteIsScoped(t *testing.T) {
	svc, repos := edgeService(t, typepb.Role_ROLE_MEMBER)
	repos.resources.EXPECT().List(mock.Anything, mock.Anything).Return(
		&platformpb.ListResourceResponse{
			Resources: []*platformpb.Resource{{Id: _resourceId}},
		}, nil)
	repos.routes.EXPECT().List(mock.Anything, []string{_resourceId}).
		Return(nil, nil)

	_, err := svc.ListDomainRoute(asUser(t, "user_1"),
		&platformpb.ListDomainRouteRequest{
			ResourceIds: []string{_resourceId, "rsrc_other"},
		})

	require.NoError(t, err)
}
