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

// ListTenant implements consolepb.ConsoleServiceServer.
func (t *Tenant) ListTenant(ctx context.Context,
	req *consolepb.ListTenantRequest,
) (*consolepb.ListTenantResponse, error) {

	szlog.Debugf("[Tenant.ListTenant] req = %v", req)

	return t.svc.ListTenant(ctx, req)
}

// GetTenant implements consolepb.ConsoleServiceServer.
func (t *Tenant) GetTenant(ctx context.Context,
	req *consolepb.GetTenantRequest,
) (*consolepb.GetTenantResponse, error) {

	szlog.Debugf("[Tenant.GetTenant] req = %v", req)

	return t.svc.GetTenant(ctx, req)
}

// CreateTenant implements consolepb.ConsoleServiceServer.
func (t *Tenant) CreateTenant(ctx context.Context,
	req *consolepb.CreateTenantRequest,
) (*consolepb.CreateTenantResponse, error) {

	szlog.Debugf("[Tenant.CreateTenant] req = %v", req)

	return t.svc.CreateTenant(ctx, req)
}

// UpdateTenant implements consolepb.ConsoleServiceServer.
func (t *Tenant) UpdateTenant(ctx context.Context,
	req *consolepb.UpdateTenantRequest,
) (*consolepb.UpdateTenantResponse, error) {

	szlog.Debugf("[Tenant.UpdateTenant] req = %v", req)

	return t.svc.UpdateTenant(ctx, req)
}

// DeleteTenant implements consolepb.ConsoleServiceServer.
func (t *Tenant) DeleteTenant(ctx context.Context,
	req *consolepb.DeleteTenantRequest,
) (*consolepb.DeleteTenantResponse, error) {

	szlog.Debugf("[Tenant.DeleteTenant] req = %v", req)

	return t.svc.DeleteTenant(ctx, req)
}
