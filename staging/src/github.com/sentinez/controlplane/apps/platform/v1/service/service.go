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
	"time"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szstorage/dbx"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/rowsize"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/protobuf/proto"
)

var _ platformpb.PlatformServiceServer = (*Service)(nil)

func New(
	tx dbx.Transactor,
	resource platformrepos.IResource,
	member platformrepos.IMember,
	tenant platformrepos.ITenant,
	cacert platformrepos.ICaCertificate,
	opts ...Option,
) *Service {
	svc := &Service{
		tx:       tx,
		resource: resource,
		member:   member,
		tenant:   tenant,
		cacert:   cacert,
		authz:    authz.New(member, resource),
		now:      time.Now,
	}
	for _, opt := range opts {
		opt.apply(svc)
	}

	return svc
}

// Option configures a Service.
type Option interface {
	apply(svc *Service)
}

type edgeOption struct {
	cluster platformrepos.IEdgeCluster
	route   platformrepos.IDomainRoute
}

func (o edgeOption) apply(svc *Service) {
	svc.cluster, svc.route = o.cluster, o.route
}

// WithEdge stores the edge clusters in cluster and the routes of the
// domains in route; a Service without it can not serve them.
func WithEdge(cluster platformrepos.IEdgeCluster,
	route platformrepos.IDomainRoute) Option {

	return edgeOption{cluster: cluster, route: route}
}

type edgeDomainOption string

func (o edgeDomainOption) apply(svc *Service) {
	svc.edgeDomain = string(o)
}

// WithEdgeDomain refuses the custom domains under base, the internal
// domain of the edges (SZ_EDGE_DOMAIN), whose names are the namespaces.
func WithEdgeDomain(base string) Option {
	return edgeDomainOption(base)
}

type Service struct {
	tx       dbx.Transactor
	resource platformrepos.IResource
	member   platformrepos.IMember
	tenant   platformrepos.ITenant
	cacert   platformrepos.ICaCertificate
	cluster  platformrepos.IEdgeCluster
	route    platformrepos.IDomainRoute
	// shell opens the shells of the edges, nil for none
	shell shellpb.ShellServiceClient
	authz *authz.Authorizer
	// edgeDomain the internal domain of the edges (SZ_EDGE_DOMAIN), no
	// custom domain is under it; "" when the edges have none
	edgeDomain string
	// now is the clock the certificates are checked against
	now func() time.Time
}

// GetResourceByDomain implements [platformpb.PlatformServiceServer].
func (svc *Service) GetResourceByDomain(ctx context.Context,
	req *platformpb.GetResourceByDomainRequest,
) (*platformpb.GetResourceByDomainResponse, error) {

	rsrc, err := svc.resource.List(ctx, byDomainOrNamespace(
		req.GetResourceDomain()))
	if err != nil {
		return nil, err
	}

	if len(rsrc.GetResources()) == 0 {
		return nil, szerror.StatusNotFoundF("resource not found!")
	}

	found := rsrc.GetResources()[0]
	if err = svc.authz.RequireResourceOf(ctx, found); err != nil {
		return nil, err
	}

	return &platformpb.GetResourceByDomainResponse{Resource: found}, nil
}

// byDomainOrNamespace the request of the resource of key: a namespace
// when it is a single label, else a custom domain.
func byDomainOrNamespace(key string) *platformpb.ListResourceRequest {
	if !strings.Contains(key, ".") {
		return &platformpb.ListResourceRequest{
			ResourceNamespace: normalize.NamespaceLabel(key)}
	}

	return &platformpb.ListResourceRequest{
		ResourceDomain: normalize.ResourceDomain(key)}
}

var (
	// errNoNamespace a resource stored with nothing the edge keys it by.
	errNoNamespace = szerror.StatusInvalidArgumentF(
		"resource.namespace or resource.domain is required")
	// errNamespaceFixed an update changing the namespace of a resource.
	errNamespaceFixed = szerror.StatusInvalidArgumentF(
		"resource.namespace cannot change once set")
)

// _resourceUpdatable the fields of a resource UpdateResource writes; the
// namespace only while it is unset (errNamespaceFixed).
var _resourceUpdatable = []string{
	platformpb.Resource_Name, platformpb.Resource_Domain,
	platformpb.Resource_Locations, platformpb.Resource_Status,
	platformpb.Resource_TlsMode, platformpb.Resource_Namespace,
}

// resourceOf is the tenant resource of the edge resource srv, normalized
// as the edge keys and matches it; errNoNamespace without a namespace or
// a domain.
func resourceOf(srv *edgepb.Resource) (*platformpb.Resource, error) {
	rsc := normalize.TenantResource(srv)
	if rsc == nil {
		return nil, errNoNamespace
	}

	if err := normalizeResource(rsc); err != nil {
		return nil, err
	}

	return rsc, nil
}

// normalizeResource sets the namespace and the domain of rsc as the edge
// keys and matches them, errNoNamespace without either, and refuses one too
// large for the edges (rowsize).
func normalizeResource(rsc *platformpb.Resource) error {
	rsc.Namespace = normalize.NamespaceLabel(rsc.GetNamespace())
	rsc.Domain = normalize.ResourceDomain(rsc.GetDomain())
	if rsc.GetNamespace() == "" && rsc.GetDomain() == "" {
		return errNoNamespace
	}

	return rowsize.Check(rsc)
}

// claim fails when the edge would not serve rsc: another resource holds
// its namespace or its custom domain, or the domain is under the internal
// one.
func (svc *Service) claim(ctx context.Context,
	rsc *platformpb.Resource) error {
	if err := svc.claimNamespace(ctx, rsc); err != nil {
		return err
	}

	return svc.claimDomain(ctx, rsc)
}

// claimNamespace fails when another resource than rsc holds its
// namespace: the edge serves one resource per namespace.
func (svc *Service) claimNamespace(ctx context.Context,
	rsc *platformpb.Resource) error {
	if rsc.GetNamespace() == "" {
		return nil
	}

	held, err := svc.resource.List(ctx, &platformpb.ListResourceRequest{
		ResourceNamespace: rsc.GetNamespace(),
	})
	if err != nil {
		return fmt.Errorf("resource.List: %w", err)
	}

	for _, other := range held.GetResources() {
		if other.GetId() != rsc.GetId() {
			return namespaceTaken(rsc)
		}
	}

	return nil
}

// namespaceTaken the AlreadyExists status of the namespace of rsc, held by
// another resource: the only unique index of the resources.
func namespaceTaken(rsc *platformpb.Resource) error {
	return szerror.StatusAlreadyExistsF(
		"resource.namespace %q is taken", rsc.GetNamespace())
}

// claimDomain fails when the edge would refuse the custom domain of rsc:
// under the internal domain, whose names are the namespaces, or held by
// another resource than rsc.
func (svc *Service) claimDomain(ctx context.Context,
	rsc *platformpb.Resource) error {
	domain := rsc.GetDomain()
	if domain == "" {
		return nil
	}

	// a resource without a namespace too: it would take the internal domain
	// of the namespace its domain names
	if normalize.UnderEdgeDomain(domain, svc.edgeDomain) {
		return szerror.StatusInvalidArgumentF("resource.domain %q is under "+
			"the edge domain %q, of the namespaces", domain, svc.edgeDomain)
	}

	held, err := svc.resource.List(ctx, &platformpb.ListResourceRequest{
		ResourceDomain: domain,
	})
	if err != nil {
		return fmt.Errorf("resource.List: %w", err)
	}

	for _, other := range held.GetResources() {
		if other.GetId() != rsc.GetId() {
			return szerror.StatusAlreadyExistsF(
				"resource.domain %q is taken", domain)
		}
	}

	return nil
}

func (svc *Service) GetResource(ctx context.Context,
	req *platformpb.GetResourceRequest,
) (*platformpb.GetResourceResponse, error) {

	rsc, err := svc.authz.RequireResource(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	// the resource without its routes
	if req.GetDefault() {
		rsc.Locations = nil
	}

	return &platformpb.GetResourceResponse{Resource: rsc}, nil
}

// CreateResource implements platformpb.PlatformServiceServer.
func (svc *Service) CreateResource(ctx context.Context,
	req *platformpb.CreateResourceRequest,
) (*platformpb.CreateResourceResponse, error) {
	err := svc.authz.RequireTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}

	rsc, err := resourceOf(req.GetResource())
	if err != nil {
		return nil, err
	}

	if err = svc.claim(ctx, rsc); err != nil {
		return nil, err
	}

	rsc.Status = req.GetStatus()
	rsc.TenantId = req.GetTenantId()

	// a new resource has no certificate: only passthrough is active, any
	// other mode pending until its certificates are uploaded
	if _, err = svc.settleStatus(ctx, rsc); err != nil {
		return nil, err
	}

	resp, err := svc.resource.Create(ctx, rsc)
	if szerror.IsAlreadyExists(err) {
		// claimed since claim, by a concurrent write
		return nil, namespaceTaken(rsc)
	}

	if err != nil {
		return nil, err
	}

	return &platformpb.CreateResourceResponse{Resource: resp}, nil
}

// DeleteResource implements platformpb.PlatformServiceServer.
func (svc *Service) DeleteResource(ctx context.Context,
	req *platformpb.DeleteResourceRequest,
) (*platformpb.DeleteResourceResponse, error) {
	_, err := svc.authz.RequireResource(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	if err = svc.resource.Delete(ctx, req.GetId()); err != nil {
		return nil, fmt.Errorf("resource.Delete: %w", err)
	}

	return &platformpb.DeleteResourceResponse{}, nil
}

// UpdateResource implements platformpb.PlatformServiceServer.
func (svc *Service) UpdateResource(ctx context.Context,
	req *platformpb.UpdateResourceRequest,
) (*platformpb.UpdateResourceResponse, error) {
	rsc, err := svc.authz.RequireResource(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(rsc)
	paths, err := protobuf.ApplyMask(rsc, req.GetResource(),
		req.GetUpdateMask(), _resourceUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = svc.checkUpdate(ctx, before, rsc); err != nil {
		return nil, err
	}

	if paths, err = svc.settleUpdate(ctx, rsc, paths); err != nil {
		return nil, err
	}

	err = svc.resource.Update(ctx, rsc, paths)
	if szerror.IsAlreadyExists(err) {
		return nil, namespaceTaken(rsc)
	}

	if err != nil {
		return nil, fmt.Errorf("resource.Update: %w", err)
	}

	auditchange.Set(ctx, before, rsc, paths)

	return &platformpb.UpdateResourceResponse{}, nil
}

// checkUpdate normalizes rsc, the update of before, and fails when it
// changes a namespace already set, or the edge would not serve its new
// namespace or custom domain (claim).
func (svc *Service) checkUpdate(ctx context.Context,
	before, rsc *platformpb.Resource) error {
	if err := normalizeResource(rsc); err != nil {
		return err
	}

	if rsc.GetNamespace() == before.GetNamespace() &&
		rsc.GetDomain() == before.GetDomain() {
		return nil
	}

	if rsc.GetNamespace() == before.GetNamespace() {
		return svc.claimDomain(ctx, rsc)
	}

	if before.GetNamespace() != "" {
		return errNamespaceFixed
	}

	return svc.claim(ctx, rsc)
}

func (svc *Service) Status(_ context.Context,
	_ *platformpb.StatusRequest) (*platformpb.StatusResponse, error) {
	return &platformpb.StatusResponse{}, nil
}

func (svc *Service) ListResource(ctx context.Context,
	req *platformpb.ListResourceRequest,
) (*platformpb.ListResourceResponse, error) {
	szlog.Infof("tenant svc: req = %v", req)

	req, ok, err := authz.ScopedTenants(ctx, svc.authz, req)
	if err != nil || !ok {
		return &platformpb.ListResourceResponse{}, err
	}

	return svc.resource.List(ctx, req)
}
