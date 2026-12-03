// Copyright 2025 Duc-Hung Ho.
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

// Package consolehandler provides the Tenant service handler.
package consolehandler

import (
	"context"

	consolesvc "github.com/sentinez/controlplane/apps/console/v1/service"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
)

var _ consolepb.ConsoleServiceServer = (*Tenant)(nil)

func New(svc *consolesvc.Service) consolepb.ConsoleServiceServer {
	return &Tenant{
		svc: svc,
	}
}

// Tenant implement tenant.ConsoleServiceServer
type Tenant struct {
	svc *consolesvc.Service
}

// GetResourceByDomain implements [consolepb.ConsoleServiceServer].
func (t *Tenant) GetResourceByDomain(ctx context.Context,
	req *consolepb.GetResourceByDomainRequest,
) (*consolepb.GetResourceByDomainResponse, error) {
	return t.svc.GetResourceByDomain(ctx, req)
}

func (t *Tenant) GetResource(ctx context.Context,
	req *consolepb.GetResourceRequest) (*consolepb.GetResourceResponse, error) {
	return t.svc.GetResource(ctx, req)
}

// CreateResource implements consolepb.ConsoleServiceServer.
func (t *Tenant) CreateResource(ctx context.Context,
	req *consolepb.CreateResourceRequest,
) (*consolepb.CreateResourceResponse, error) {

	return t.svc.CreateResource(ctx, req)
}

// DeleteResource implements consolepb.ConsoleServiceServer.
func (t *Tenant) DeleteResource(ctx context.Context,
	req *consolepb.DeleteResourceRequest,
) (*consolepb.DeleteResourceResponse, error) {

	return t.svc.DeleteResource(ctx, req)
}

// UpdateResource implements consolepb.ConsoleServiceServer.
func (t *Tenant) UpdateResource(ctx context.Context,
	req *consolepb.UpdateResourceRequest,
) (*consolepb.UpdateResourceResponse, error) {

	return t.svc.UpdateResource(ctx, req)
}

func (t *Tenant) ListResource(ctx context.Context,
	req *consolepb.ListResourceRequest,
) (*consolepb.ListResourceResponse, error) {

	return t.svc.ListResource(ctx, req)
}

// Status implement function of tenant.ConsoleServiceServer
func (t *Tenant) Status(ctx context.Context,
	req *consolepb.StatusRequest,
) (*consolepb.StatusResponse, error) {

	_, _ = ctx, req

	return &consolepb.StatusResponse{Message: "OK"}, nil
}
