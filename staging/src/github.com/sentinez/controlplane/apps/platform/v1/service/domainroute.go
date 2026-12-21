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
	"strings"

	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/pkg/szdef/prefix"
	"github.com/sentinez/pkg/szerror"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// The policies whose targets carry a weight, a priority.
const (
	_weighted = platformpb.SteeringPolicy_STEERING_POLICY_WEIGHTED
	_failover = platformpb.SteeringPolicy_STEERING_POLICY_FAILOVER
)

// ListDomainRoute implements platformpb.PlatformServiceServer: the routes of
// the resources the caller may read.
func (svc *Service) ListDomainRoute(ctx context.Context,
	req *platformpb.ListDomainRouteRequest,
) (*platformpb.ListDomainRouteResponse, error) {

	req, ok, err := authz.Scoped(ctx, svc.authz, req)
	if err != nil || !ok {
		return &platformpb.ListDomainRouteResponse{}, err
	}

	routes, err := svc.route.List(ctx, req.GetResourceIds())
	if err != nil {
		return nil, fmt.Errorf("route.List: %w", err)
	}

	return &platformpb.ListDomainRouteResponse{Routes: routes}, nil
}

// SetDomainRoute implements platformpb.PlatformServiceServer; super admin
// only. It replaces the route the resource has.
func (svc *Service) SetDomainRoute(ctx context.Context,
	req *platformpb.SetDomainRouteRequest,
) (*platformpb.SetDomainRouteResponse, error) {

	if err := svc.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	resource, err := svc.getResource(ctx, req.GetResourceId())
	if err != nil {
		return nil, err
	}

	targets, err := svc.routeTargets(ctx, req)
	if err != nil {
		return nil, err
	}

	route := &platformpb.DomainRoute{
		Id:      DomainRouteId(resource.GetId()),
		Policy:  req.GetPolicy(),
		Targets: targets,
		Owner: &typepb.Owner{
			ResourceId: resource.GetId(),
			TenantId:   resource.GetTenantId(),
		},
	}
	if err = svc.route.Upsert(ctx, route); err != nil {
		return nil, fmt.Errorf("route.Upsert: %w", err)
	}

	return &platformpb.SetDomainRouteResponse{Route: route}, nil
}

// DeleteDomainRoute implements platformpb.PlatformServiceServer; super admin
// only. Deleting a route that does not exist is not an error.
func (svc *Service) DeleteDomainRoute(ctx context.Context,
	req *platformpb.DeleteDomainRouteRequest,
) (*platformpb.DeleteDomainRouteResponse, error) {

	if err := svc.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	err := svc.route.Delete(ctx, DomainRouteId(req.GetResourceId()))
	if err != nil {
		return nil, fmt.Errorf("route.Delete: %w", err)
	}

	return &platformpb.DeleteDomainRouteResponse{}, nil
}

// DomainRouteId the id of the route of the resource resourceId: the random
// part of the resource id under the DomainRoute prefix.
func DomainRouteId(resourceId string) string {
	return prefix.DomainRoute.Key() +
		strings.TrimPrefix(resourceId, prefix.TenantResource.Key())
}

// getResource returns the resource, or a NotFound status when it is
// missing.
func (svc *Service) getResource(ctx context.Context,
	id string) (*platformpb.Resource, error) {

	resource, err := svc.resource.Get(ctx, id)
	if szerror.IsNotFound(err) {
		return nil, szerror.StatusNotFoundF("resource not found: id=%s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("resource.Get: %w", err)
	}

	return resource, nil
}

// routeTargets the targets of req as stored: each of an existing cluster,
// once, holding only what its policy reads (a weight, a priority).
func (svc *Service) routeTargets(ctx context.Context,
	req *platformpb.SetDomainRouteRequest) ([]*platformpb.RouteTarget, error) {

	policy := req.GetPolicy()
	targets := make([]*platformpb.RouteTarget, 0, len(req.GetTargets()))
	seen := make(map[string]struct{}, len(req.GetTargets()))
	for _, t := range req.GetTargets() {
		if _, ok := seen[t.GetClusterId()]; ok {
			return nil, szerror.StatusInvalidArgumentF(
				"cluster %s is targeted twice", t.GetClusterId())
		}
		seen[t.GetClusterId()] = struct{}{}

		if _, err := svc.getEdgeCluster(ctx, t.GetClusterId()); err != nil {
			return nil, err
		}

		targets = append(targets, targetOf(policy, t))
	}

	if err := checkTargets(policy, targets); err != nil {
		return nil, err
	}

	return targets, nil
}

// targetOf t with only the fields policy reads.
func targetOf(policy platformpb.SteeringPolicy,
	t *platformpb.RouteTarget) *platformpb.RouteTarget {

	target := &platformpb.RouteTarget{ClusterId: t.GetClusterId()}
	switch policy {
	case _weighted:
		target.Weight = t.GetWeight()
	case _failover:
		target.Priority = t.GetPriority()
	}

	return target
}

// checkTargets fails with InvalidArgument unless the weights of a weighted
// route sum to 100, and the priorities of a failover route are set and
// differ.
func checkTargets(policy platformpb.SteeringPolicy,
	targets []*platformpb.RouteTarget) error {

	var sum int32
	priorities := make(map[int32]struct{}, len(targets))
	for _, t := range targets {
		sum += t.GetWeight()
		if policy != _failover {
			continue
		}

		if _, ok := priorities[t.GetPriority()]; ok || t.GetPriority() < 1 {
			return szerror.StatusInvalidArgumentF(
				"failover priorities must be set and differ")
		}
		priorities[t.GetPriority()] = struct{}{}
	}

	if policy == _weighted && sum != 100 {
		return szerror.StatusInvalidArgumentF(
			"weighted route weights sum to %d, not 100", sum)
	}

	return nil
}
