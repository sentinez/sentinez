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

// ListMember implements consolepb.ConsoleServiceServer.
func (t *Tenant) ListMember(ctx context.Context,
	req *consolepb.ListMemberRequest) (*consolepb.ListMemberResponse, error) {

	szlog.Debugf("[Tenant.ListMember] req = %v", req)

	return t.svc.ListMember(ctx, req)
}

// GetMember implements consolepb.ConsoleServiceServer.
func (t *Tenant) GetMember(ctx context.Context,
	req *consolepb.GetMemberRequest) (*consolepb.GetMemberResponse, error) {

	szlog.Debugf("[Tenant.GetMember] req = %v", req)

	return t.svc.GetMember(ctx, req)
}

// CreateMember implements consolepb.ConsoleServiceServer.
func (t *Tenant) CreateMember(ctx context.Context,
	req *consolepb.CreateMemberRequest,
) (*consolepb.CreateMemberResponse, error) {

	szlog.Debugf("[Tenant.CreateMember] req = %v", req)

	return t.svc.CreateMember(ctx, req)
}

// UpdateMember implements consolepb.ConsoleServiceServer.
func (t *Tenant) UpdateMember(ctx context.Context,
	req *consolepb.UpdateMemberRequest,
) (*consolepb.UpdateMemberResponse, error) {

	szlog.Debugf("[Tenant.UpdateMember] req = %v", req)

	return t.svc.UpdateMember(ctx, req)
}

// DeleteMember implements consolepb.ConsoleServiceServer.
func (t *Tenant) DeleteMember(ctx context.Context,
	req *consolepb.DeleteMemberRequest,
) (*consolepb.DeleteMemberResponse, error) {

	szlog.Debugf("[Tenant.DeleteMember] req = %v", req)

	return t.svc.DeleteMember(ctx, req)
}
