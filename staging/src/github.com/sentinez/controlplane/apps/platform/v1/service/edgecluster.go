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
	"fmt"

	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/pkg/szcodec/protobuf"
	"github.com/sentinez/pkg/szerror"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	"google.golang.org/protobuf/proto"
)

// _edgeClusterUpdatable the fields of a cluster UpdateEdgeCluster writes.
var _edgeClusterUpdatable = []string{
	platformpb.EdgeCluster_Name, platformpb.EdgeCluster_Region,
	platformpb.EdgeCluster_City, platformpb.EdgeCluster_Country,
	platformpb.EdgeCluster_Status, platformpb.EdgeCluster_Nodes,
	platformpb.EdgeCluster_Anycast,
}

// ListEdgeCluster implements platformpb.PlatformServiceServer: the clusters
// belong to no tenant, every signed-in caller reads them.
func (svc *Service) ListEdgeCluster(ctx context.Context,
	req *platformpb.ListEdgeClusterRequest,
) (*platformpb.ListEdgeClusterResponse, error) {

	resp, err := svc.cluster.List(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("cluster.List: %w", err)
	}

	return resp, nil
}

// GetEdgeCluster implements platformpb.PlatformServiceServer.
func (svc *Service) GetEdgeCluster(ctx context.Context,
	req *platformpb.GetEdgeClusterRequest,
) (*platformpb.GetEdgeClusterResponse, error) {

	cluster, err := svc.getEdgeCluster(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	return &platformpb.GetEdgeClusterResponse{Cluster: cluster}, nil
}

// CreateEdgeCluster implements platformpb.PlatformServiceServer; super admin
// only.
func (svc *Service) CreateEdgeCluster(ctx context.Context,
	req *platformpb.CreateEdgeClusterRequest,
) (*platformpb.CreateEdgeClusterResponse, error) {

	if err := svc.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	cluster := proto.CloneOf(req.GetCluster())
	if cluster.GetStatus() == 0 {
		cluster.Status =
			platformpb.EdgeClusterStatus_EDGE_CLUSTER_STATUS_HEALTHY
	}

	if err := checkEdgeCluster(cluster); err != nil {
		return nil, err
	}

	created, err := svc.cluster.Create(ctx, cluster)
	if err != nil {
		return nil, fmt.Errorf("cluster.Create: %w", err)
	}

	return &platformpb.CreateEdgeClusterResponse{Cluster: created}, nil
}

// UpdateEdgeCluster implements platformpb.PlatformServiceServer; super admin
// only.
func (svc *Service) UpdateEdgeCluster(ctx context.Context,
	req *platformpb.UpdateEdgeClusterRequest,
) (*platformpb.UpdateEdgeClusterResponse, error) {

	if err := svc.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	cluster, err := svc.getEdgeCluster(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(cluster)
	paths, err := protobuf.ApplyMask(cluster, req.GetCluster(),
		req.GetUpdateMask(), _edgeClusterUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = checkEdgeCluster(cluster); err != nil {
		return nil, err
	}

	if err = svc.cluster.Update(ctx, cluster, paths); err != nil {
		return nil, fmt.Errorf("cluster.Update: %w", err)
	}

	auditchange.Set(ctx, before, cluster, paths)

	return &platformpb.UpdateEdgeClusterResponse{Cluster: cluster}, nil
}

// DeleteEdgeCluster implements platformpb.PlatformServiceServer; super admin
// only, and InvalidArgument while a route targets the cluster.
func (svc *Service) DeleteEdgeCluster(ctx context.Context,
	req *platformpb.DeleteEdgeClusterRequest,
) (*platformpb.DeleteEdgeClusterResponse, error) {

	if err := svc.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	if _, err := svc.getEdgeCluster(ctx, req.GetId()); err != nil {
		return nil, err
	}

	routes, err := svc.route.CountTargeting(ctx, req.GetId())
	if err != nil {
		return nil, fmt.Errorf("route.CountTargeting: %w", err)
	}

	if routes != 0 {
		return nil, szerror.StatusInvalidArgumentF(
			"%d domain routes target the cluster %s", routes, req.GetId())
	}

	if err = svc.cluster.Delete(ctx, req.GetId()); err != nil {
		return nil, fmt.Errorf("cluster.Delete: %w", err)
	}

	return &platformpb.DeleteEdgeClusterResponse{}, nil
}

// getEdgeCluster returns the cluster, or a NotFound status when it is
// missing.
func (svc *Service) getEdgeCluster(ctx context.Context,
	id string) (*platformpb.EdgeCluster, error) {

	cluster, err := svc.cluster.Get(ctx, id)
	if szerror.IsNotFound(err) {
		return nil, szerror.StatusNotFoundF("edge cluster not found: id=%s",
			id)
	}
	if err != nil {
		return nil, fmt.Errorf("cluster.Get: %w", err)
	}

	return cluster, nil
}

// checkEdgeCluster fails with InvalidArgument unless cluster has a name, a
// region and a status: the fields the validation of a partial update
// cannot require.
func checkEdgeCluster(cluster *platformpb.EdgeCluster) error {
	switch {
	case cluster.GetName() == "":
		return szerror.StatusInvalidArgumentF("cluster.name is required")
	case cluster.GetRegion() == 0:
		return szerror.StatusInvalidArgumentF("cluster.region is required")
	case cluster.GetStatus() == 0:
		return szerror.StatusInvalidArgumentF("cluster.status is required")
	default:
		return nil
	}
}
