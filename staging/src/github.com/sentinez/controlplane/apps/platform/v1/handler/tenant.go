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

// Package platformhandler provides the Tenant service handler.
package platformhandler

import (
	"context"

	platformsvc "github.com/sentinez/controlplane/apps/platform/v1/service"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

var _ platformpb.PlatformServiceServer = (*Tenant)(nil)

func New(svc *platformsvc.Service) platformpb.PlatformServiceServer {
	return &Tenant{
		svc: svc,
	}
}

// Tenant implement tenant.PlatformServiceServer
type Tenant struct {
	svc *platformsvc.Service
}

// GetResourceByDomain implements [platformpb.PlatformServiceServer].
func (t *Tenant) GetResourceByDomain(ctx context.Context,
	req *platformpb.GetResourceByDomainRequest,
) (*platformpb.GetResourceByDomainResponse, error) {
	return t.svc.GetResourceByDomain(ctx, req)
}

func (t *Tenant) GetResource(ctx context.Context,
	req *platformpb.GetResourceRequest,
) (*platformpb.GetResourceResponse, error) {
	return t.svc.GetResource(ctx, req)
}

// CreateResource implements platformpb.PlatformServiceServer.
func (t *Tenant) CreateResource(ctx context.Context,
	req *platformpb.CreateResourceRequest,
) (*platformpb.CreateResourceResponse, error) {

	return t.svc.CreateResource(ctx, req)
}

// DeleteResource implements platformpb.PlatformServiceServer.
func (t *Tenant) DeleteResource(ctx context.Context,
	req *platformpb.DeleteResourceRequest,
) (*platformpb.DeleteResourceResponse, error) {

	return t.svc.DeleteResource(ctx, req)
}

// UpdateResource implements platformpb.PlatformServiceServer.
func (t *Tenant) UpdateResource(ctx context.Context,
	req *platformpb.UpdateResourceRequest,
) (*platformpb.UpdateResourceResponse, error) {

	return t.svc.UpdateResource(ctx, req)
}

func (t *Tenant) ListResource(ctx context.Context,
	req *platformpb.ListResourceRequest,
) (*platformpb.ListResourceResponse, error) {

	return t.svc.ListResource(ctx, req)
}

// Status implement function of tenant.PlatformServiceServer
func (t *Tenant) Status(ctx context.Context,
	req *platformpb.StatusRequest,
) (*platformpb.StatusResponse, error) {

	_, _ = ctx, req

	return &platformpb.StatusResponse{Message: "OK"}, nil
}
