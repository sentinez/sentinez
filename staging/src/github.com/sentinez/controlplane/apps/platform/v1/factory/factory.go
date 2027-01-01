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

package platformfac

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/engines"
	platformhandler "github.com/sentinez/controlplane/apps/platform/v1/handler"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	cacertrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/cacertificates"
	domainrouterepo "github.com/sentinez/controlplane/apps/platform/v1/repos/domainroutes"
	edgeclusterrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/edgeclusters"
	memberrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/members"
	resourcerepo "github.com/sentinez/controlplane/apps/platform/v1/repos/resources"
	tenantrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/tenants"
	platformsvc "github.com/sentinez/controlplane/apps/platform/v1/service"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewDefaultHandler initializes the Tenant handler with its dependencies.
func NewDefaultHandler(ctx context.Context,
	conf *settingpb.Config) (platformpb.PlatformServiceServer, error) {
	service, err := NewDefaultService(ctx, conf)
	if err != nil {
		return nil, err
	}

	return platformhandler.New(service), nil
}

// NewDefaultService initializes the Tenant service.
func NewDefaultService(ctx context.Context,
	conf *settingpb.Config) (*platformsvc.Service, error) {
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

	sealer, err := seal.NewSealerFromEnv()
	if err != nil {
		return nil, fmt.Errorf("data key: %w", err)
	}

	cacrepo, err := cacertrepo.New(ctx, p, sealer)
	if err != nil {
		return nil, fmt.Errorf("ca certificate repo: %w", err)
	}

	edge, err := newEdge(ctx, conf, p)
	if err != nil {
		return nil, err
	}

	return platformsvc.New(p, rscrepo, mbrrepo, tntrepo, cacrepo,
		edge...), nil
}

// newEdge the options of the service storing the edge clusters and the
// routes of the domains, naming the domain of the edges and opening their
// shells.
func newEdge(ctx context.Context, conf *settingpb.Config,
	p dbx.Platform) ([]platformsvc.Option, error) {

	clusters, err := edgeclusterrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("edge cluster repo: %w", err)
	}

	routes, err := domainrouterepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("domain route repo: %w", err)
	}

	opts := []platformsvc.Option{
		platformsvc.WithEdge(clusters, routes),
		platformsvc.WithEdgeDomain(conf.Get(settingpb.Sz_SZ_EDGE_DOMAIN)),
	}

	key := settingpb.Sz_SZ_SHELL_URI
	if uri := conf.Get(key); uri != "" {
		// it connects at its first call: szshell may be down
		shell, err := clients.DialShell(uri, connection.TLSFromConfig(conf))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		opts = append(opts, platformsvc.WithShell(shell))
	}

	return opts, nil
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
) (platformrepos.IMember, platformrepos.IResource, error) {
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
