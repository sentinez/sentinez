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

// ListMember implements platformpb.PlatformServiceServer.
func (t *Tenant) ListMember(ctx context.Context,
	req *platformpb.ListMemberRequest) (*platformpb.ListMemberResponse, error) {

	szlog.Debugf("[Tenant.ListMember] req = %v", req)

	return t.svc.ListMember(ctx, req)
}

// GetMember implements platformpb.PlatformServiceServer.
func (t *Tenant) GetMember(ctx context.Context,
	req *platformpb.GetMemberRequest) (*platformpb.GetMemberResponse, error) {

	szlog.Debugf("[Tenant.GetMember] req = %v", req)

	return t.svc.GetMember(ctx, req)
}

// CreateMember implements platformpb.PlatformServiceServer.
func (t *Tenant) CreateMember(ctx context.Context,
	req *platformpb.CreateMemberRequest,
) (*platformpb.CreateMemberResponse, error) {

	szlog.Debugf("[Tenant.CreateMember] req = %v", req)

	return t.svc.CreateMember(ctx, req)
}

// UpdateMember implements platformpb.PlatformServiceServer.
func (t *Tenant) UpdateMember(ctx context.Context,
	req *platformpb.UpdateMemberRequest,
) (*platformpb.UpdateMemberResponse, error) {

	szlog.Debugf("[Tenant.UpdateMember] req = %v", req)

	return t.svc.UpdateMember(ctx, req)
}

// DeleteMember implements platformpb.PlatformServiceServer.
func (t *Tenant) DeleteMember(ctx context.Context,
	req *platformpb.DeleteMemberRequest,
) (*platformpb.DeleteMemberResponse, error) {

	szlog.Debugf("[Tenant.DeleteMember] req = %v", req)

	return t.svc.DeleteMember(ctx, req)
}
