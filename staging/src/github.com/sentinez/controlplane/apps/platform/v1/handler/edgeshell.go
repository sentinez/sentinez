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

package platformhandler

import (
	"context"

	"github.com/sentinez/common/szlog"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

// ListEdgeNode implements platformpb.PlatformServiceServer.
func (t *Tenant) ListEdgeNode(ctx context.Context,
	req *platformpb.ListEdgeNodeRequest,
) (*platformpb.ListEdgeNodeResponse, error) {

	szlog.Debugf("[Tenant.ListEdgeNode] req = %v", req)

	return t.svc.ListEdgeNode(ctx, req)
}

// OpenEdgeShell implements platformpb.PlatformServiceServer.
func (t *Tenant) OpenEdgeShell(ctx context.Context,
	req *platformpb.OpenEdgeShellRequest,
) (*platformpb.OpenEdgeShellResponse, error) {

	szlog.Debugf("[Tenant.OpenEdgeShell] req = %v", req)

	return t.svc.OpenEdgeShell(ctx, req)
}
