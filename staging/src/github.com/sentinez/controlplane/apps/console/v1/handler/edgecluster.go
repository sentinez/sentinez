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

package consolehandler

import (
	"context"

	"github.com/sentinez/pkg/szlog"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
)

// ListEdgeCluster implements consolepb.ConsoleServiceServer.
func (t *Tenant) ListEdgeCluster(ctx context.Context,
	req *consolepb.ListEdgeClusterRequest,
) (*consolepb.ListEdgeClusterResponse, error) {

	szlog.Debugf("[Tenant.ListEdgeCluster] req = %v", req)

	return t.svc.ListEdgeCluster(ctx, req)
}

// GetEdgeCluster implements consolepb.ConsoleServiceServer.
func (t *Tenant) GetEdgeCluster(ctx context.Context,
	req *consolepb.GetEdgeClusterRequest,
) (*consolepb.GetEdgeClusterResponse, error) {

	szlog.Debugf("[Tenant.GetEdgeCluster] req = %v", req)

	return t.svc.GetEdgeCluster(ctx, req)
}

// CreateEdgeCluster implements consolepb.ConsoleServiceServer.
func (t *Tenant) CreateEdgeCluster(ctx context.Context,
	req *consolepb.CreateEdgeClusterRequest,
) (*consolepb.CreateEdgeClusterResponse, error) {

	szlog.Debugf("[Tenant.CreateEdgeCluster] req = %v", req)

	return t.svc.CreateEdgeCluster(ctx, req)
}

// UpdateEdgeCluster implements consolepb.ConsoleServiceServer.
func (t *Tenant) UpdateEdgeCluster(ctx context.Context,
	req *consolepb.UpdateEdgeClusterRequest,
) (*consolepb.UpdateEdgeClusterResponse, error) {

	szlog.Debugf("[Tenant.UpdateEdgeCluster] req = %v", req)

	return t.svc.UpdateEdgeCluster(ctx, req)
}

// DeleteEdgeCluster implements consolepb.ConsoleServiceServer.
func (t *Tenant) DeleteEdgeCluster(ctx context.Context,
	req *consolepb.DeleteEdgeClusterRequest,
) (*consolepb.DeleteEdgeClusterResponse, error) {

	szlog.Debugf("[Tenant.DeleteEdgeCluster] req = %v", req)

	return t.svc.DeleteEdgeCluster(ctx, req)
}
