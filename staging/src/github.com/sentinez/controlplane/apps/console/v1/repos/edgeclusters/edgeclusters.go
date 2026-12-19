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

// Package edgeclusterrepo stores the edge clusters in postgres.
package edgeclusterrepo

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	consolerepos "github.com/sentinez/controlplane/apps/console/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szdef/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ consolerepos.IEdgeCluster = (*EdgeClusters)(nil)

// EdgeClusters the postgres IEdgeCluster.
type EdgeClusters struct {
	storage dbx.Database[consolepb.EdgeCluster]
}

// New returns the IEdgeCluster of the database of appConf.
func New(ctx context.Context,
	appConf *settingpb.Config) (consolerepos.IEdgeCluster, error) {

	storage, err := postgres.New[consolepb.EdgeCluster](ctx, appConf,
		schema.ConsoleEdgeClusters())
	if err != nil {
		return nil, err
	}

	return &EdgeClusters{storage: storage}, nil
}

// Create implements IEdgeCluster: it stores cluster under a new id.
func (r *EdgeClusters) Create(ctx context.Context,
	cluster *consolepb.EdgeCluster) (*consolepb.EdgeCluster, error) {

	cluster.Id = szrand.NewUUID(szprefix.EdgeCluster)
	q := postgres.InsertReturning(r.storage, clusterRow(cluster),
		consolepb.EdgeClusterColumns()...)
	return r.storage.CollectOneRow(ctx, q,
		consolepb.ScanOneEdgeCluster)
}

// Get implements IEdgeCluster.
func (r *EdgeClusters) Get(ctx context.Context,
	id string) (*consolepb.EdgeCluster, error) {

	q := r.selectQ(nil).Where(sq.Eq{consolepb.EdgeCluster_Id: id})

	return r.storage.CollectOneRow(ctx, q, consolepb.ScanOneEdgeCluster)
}

// Update implements IEdgeCluster; a path of no column is skipped.
func (r *EdgeClusters) Update(ctx context.Context,
	cluster *consolepb.EdgeCluster, paths []string) error {

	q := postgres.UpdateBuilder(r.storage, cluster.GetId()).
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
	req *consolepb.ListEdgeClusterRequest,
) (*consolepb.ListEdgeClusterResponse, error) {

	var conds []sq.Sqlizer
	if region := req.GetRegion(); region != 0 {
		conds = append(conds, sq.Eq{consolepb.EdgeCluster_Region: region})
	}

	q := r.selectQ(req.GetPage())
	for _, cond := range conds {
		q = q.Where(cond)
	}

	clusters, err := r.storage.CollectRows(ctx, q,
		consolepb.ScanEdgeCluster)
	if err != nil {
		return nil, err
	}

	resp := &consolepb.ListEdgeClusterResponse{Clusters: clusters}
	if req.GetPage().GetTotal() {
		resp.Total, err = r.total(ctx, conds)
	}

	return resp, err
}

// total counts the rows matching conds.
func (r *EdgeClusters) total(ctx context.Context,
	conds []sq.Sqlizer) (int64, error) {

	q := postgres.CountBuilder(r.storage)
	for _, cond := range conds {
		q = q.Where(cond)
	}

	var total int64
	err := r.storage.Query(ctx, q, &total)

	return total, err
}

// clusterRow the stored columns of cluster.
func clusterRow(cluster *consolepb.EdgeCluster) postgres.M {
	return postgres.M{
		consolepb.EdgeCluster_Id:      cluster.GetId(),
		consolepb.EdgeCluster_Name:    cluster.GetName(),
		consolepb.EdgeCluster_Region:  cluster.GetRegion(),
		consolepb.EdgeCluster_City:    cluster.GetCity(),
		consolepb.EdgeCluster_Country: cluster.GetCountry(),
		consolepb.EdgeCluster_Status:  cluster.GetStatus(),
		consolepb.EdgeCluster_Nodes:   cluster.GetNodes(),
		consolepb.EdgeCluster_Anycast: anycastOf(cluster),
	}
}

// anycastOf the addresses of cluster, empty rather than NULL.
func anycastOf(cluster *consolepb.EdgeCluster) []string {
	if len(cluster.GetAnycast()) == 0 {
		return []string{}
	}

	return cluster.GetAnycast()
}

func (r *EdgeClusters) selectQ(page *typepb.Pages) sq.SelectBuilder {
	return postgres.SelectBuilder(r.storage, page,
		consolepb.EdgeClusterColumns()...)
}
