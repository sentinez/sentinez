// Copyright 2025 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package consolefac

import (
	"context"
	"fmt"

	consolehandler "github.com/sentinez/controlplane/apps/console/v1/handler"
	consolerepos "github.com/sentinez/controlplane/apps/console/v1/repos"
	cacertrepo "github.com/sentinez/controlplane/apps/console/v1/repos/cacertificates"
	domainrouterepo "github.com/sentinez/controlplane/apps/console/v1/repos/domainroutes"
	edgeclusterrepo "github.com/sentinez/controlplane/apps/console/v1/repos/edgeclusters"
	memberrepo "github.com/sentinez/controlplane/apps/console/v1/repos/members"
	resourcerepo "github.com/sentinez/controlplane/apps/console/v1/repos/resources"
	tenantrepo "github.com/sentinez/controlplane/apps/console/v1/repos/tenants"
	consolesvc "github.com/sentinez/controlplane/apps/console/v1/service"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/pkg/szsecurity/szseal"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/platform/engines"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewDefaultHandler initializes the Tenant handler with its dependencies.
func NewDefaultHandler(ctx context.Context,
	conf *settingpb.Config) (consolepb.ConsoleServiceServer, error) {
	service, err := NewDefaultService(ctx, conf)
	if err != nil {
		return nil, err
	}

	return consolehandler.New(service), nil
}

// NewDefaultService initializes the Tenant service.
func NewDefaultService(ctx context.Context,
	conf *settingpb.Config) (*consolesvc.Service, error) {
	p, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	mbrrepo, rscrepo, err := newMembership(ctx, p)
	if err != nil {
		return nil, err
	}

	tntrepo, err := tenantrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("tenant repo: %w", err)
	}

	sealer, err := szseal.NewSealerFromEnv()
	if err != nil {
		return nil, fmt.Errorf("data key: %w", err)
	}

	cacrepo, err := cacertrepo.New(ctx, p, sealer)
	if err != nil {
		return nil, fmt.Errorf("ca certificate repo: %w", err)
	}

	edge, err := newEdge(ctx, p)
	if err != nil {
		return nil, err
	}

	return consolesvc.New(p, rscrepo, mbrrepo, tntrepo, cacrepo, edge,
		consolesvc.WithEdgeDomain(conf.Get(settingpb.Sz_SZ_EDGE_DOMAIN))), nil
}

// newEdge the option of the service storing the edge clusters and the
// routes of the domains.
func newEdge(ctx context.Context,
	p dbx.Platform) (consolesvc.Option, error) {

	clusters, err := edgeclusterrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("edge cluster repo: %w", err)
	}

	routes, err := domainrouterepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("domain route repo: %w", err)
	}

	return consolesvc.WithEdge(clusters, routes), nil
}

// NewAuthorizer returns the Authorizer that decides from the memberships and
// the resources of the tenants, for the services that scope what they give
// to the tenants of the caller.
func NewAuthorizer(ctx context.Context,
	conf *settingpb.Config) (*authz.Authorizer, error) {
	p, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	members, resources, err := newMembership(ctx, p)
	if err != nil {
		return nil, err
	}

	return authz.New(members, resources), nil
}

// newMembership the repositories of who may reach what: the members of the
// tenants, and their resources.
func newMembership(ctx context.Context, p dbx.Platform,
) (consolerepos.IMember, consolerepos.IResource, error) {
	members, err := memberrepo.New(ctx, p)
	if err != nil {
		return nil, nil, fmt.Errorf("member repo: %w", err)
	}

	resources, err := resourcerepo.New(ctx, p)
	if err != nil {
		return nil, nil, fmt.Errorf("resource repo: %w", err)
	}

	return members, resources, nil
}
