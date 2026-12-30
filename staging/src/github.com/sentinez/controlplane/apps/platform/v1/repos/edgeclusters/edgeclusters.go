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

// Package edgeclusterrepo stores the edge clusters in sqlb.
package edgeclusterrepo

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ platformrepos.IEdgeCluster = (*EdgeClusters)(nil)

// EdgeClusters the postgres IEdgeCluster.
type EdgeClusters struct {
	storage dbx.Database[platformpb.EdgeCluster]
}

// New returns the IEdgeCluster of the platform p.
func New(ctx context.Context,
	p dbx.Platform) (platformrepos.IEdgeCluster, error) {

	storage, err := sqlb.Open[platformpb.EdgeCluster](
		ctx,
		p,
		schema.PlatformEdgeClusters(),
	)
	if err != nil {
		return nil, err
	}

	return &EdgeClusters{storage: storage}, nil
}

// Create implements IEdgeCluster: it stores cluster under a new id.
func (r *EdgeClusters) Create(ctx context.Context,
	cluster *platformpb.EdgeCluster) (*platformpb.EdgeCluster, error) {

	cluster.Id = szrand.NewUUID(prefix.EdgeCluster)
	q := sqlb.InsertReturning(r.storage, clusterRow(cluster),
		platformpb.EdgeClusterColumns()...)
	return r.storage.CollectOneRow(ctx, q,
		platformpb.ScanOneEdgeCluster)
}

// Get implements IEdgeCluster.
func (r *EdgeClusters) Get(ctx context.Context,
	id string) (*platformpb.EdgeCluster, error) {

	q := r.selectQ(nil).Where(sqlb.Eq{platformpb.EdgeCluster_Id: id})

	return r.storage.CollectOneRow(ctx, q, platformpb.ScanOneEdgeCluster)
}

// Update implements IEdgeCluster; a path of no column is skipped.
func (r *EdgeClusters) Update(ctx context.Context,
	cluster *platformpb.EdgeCluster, paths []string) error {

	q := sqlb.UpdateBuilder(r.storage, cluster.GetId()).
		SetMap(clusterRow(cluster).Only(paths))
	_, err := r.storage.Exec(ctx, q)

	return err
}

// Delete implements IEdgeCluster.
func (r *EdgeClusters) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// List implements IEdgeCluster.
func (r *EdgeClusters) List(ctx context.Context,
	req *platformpb.ListEdgeClusterRequest,
) (*platformpb.ListEdgeClusterResponse, error) {

	var conds []sqlb.Sqlizer
	if region := req.GetRegion(); region != 0 {
		conds = append(conds, sqlb.Eq{platformpb.EdgeCluster_Region: region})
	}

	q := r.selectQ(req.GetPage())
	for _, cond := range conds {
		q = q.Where(cond)
	}

	clusters, err := r.storage.CollectRows(ctx, q,
		platformpb.ScanEdgeCluster)
	if err != nil {
		return nil, err
	}

	resp := &platformpb.ListEdgeClusterResponse{Clusters: clusters}
	if req.GetPage().GetTotal() {
		resp.Total, err = r.total(ctx, conds)
	}

	return resp, err
}

// total counts the rows matching conds.
func (r *EdgeClusters) total(ctx context.Context,
	conds []sqlb.Sqlizer) (int64, error) {

	q := sqlb.CountBuilder(r.storage)
	for _, cond := range conds {
		q = q.Where(cond)
	}

	var total int64
	err := r.storage.Query(ctx, q, &total)

	return total, err
}

// clusterRow the stored columns of cluster.
func clusterRow(cluster *platformpb.EdgeCluster) sqlb.M {
	return sqlb.M{
		platformpb.EdgeCluster_Id:      cluster.GetId(),
		platformpb.EdgeCluster_Name:    cluster.GetName(),
		platformpb.EdgeCluster_Region:  cluster.GetRegion(),
		platformpb.EdgeCluster_City:    cluster.GetCity(),
		platformpb.EdgeCluster_Country: cluster.GetCountry(),
		platformpb.EdgeCluster_Status:  cluster.GetStatus(),
		platformpb.EdgeCluster_Nodes:   cluster.GetNodes(),
		platformpb.EdgeCluster_Anycast: anycastOf(cluster),
	}
}

// anycastOf the addresses of cluster, empty rather than NULL.
func anycastOf(cluster *platformpb.EdgeCluster) []string {
	if len(cluster.GetAnycast()) == 0 {
		return []string{}
	}

	return cluster.GetAnycast()
}

func (r *EdgeClusters) selectQ(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(r.storage, page,
		platformpb.EdgeClusterColumns()...)
}
