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

package analyticfac

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/engines"
	analytichdl "github.com/sentinez/controlplane/apps/analytic/v1/handler"
	activitiesrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/activities"
	dashboardsrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/dashboards"
	eventsrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/events"
	recapsrepo "github.com/sentinez/controlplane/apps/analytic/v1/repos/recaps"
	analyticsvc "github.com/sentinez/controlplane/apps/analytic/v1/service"
	platformfac "github.com/sentinez/controlplane/apps/platform/v1/factory"
	resourcerepo "github.com/sentinez/controlplane/apps/platform/v1/repos/resources"
	tenantrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/tenants"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewDefaultService initializes the Analytic service.
func NewDefaultService(ctx context.Context,
	appConf *settingpb.Config,
	az *authz.Authorizer,
) (*analyticsvc.AnalyticService, error) {
	p, err := engines.Open(appConf)
	if err != nil {
		return nil, err
	}

	activities, err := activitiesrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("activities repo: %w", err)
	}

	dashboards, err := dashboardsrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("dashboards repo: %w", err)
	}

	events, err := eventsrepo.New(ctx, appConf)
	if err != nil {
		return nil, fmt.Errorf("events repo: %w", err)
	}

	recaps, err := newRecaps(ctx, p)
	if err != nil {
		return nil, err
	}

	cache, err := newCache(appConf)
	if err != nil {
		return nil, err
	}

	return analyticsvc.New(appConf, activities, dashboards, events, az,
		recaps, cache), nil
}

const (
	_mib = 1 << 20
	// _cacheMiB the size of the cache without SZ_ANALYTIC_CACHE_SIZE.
	_cacheMiB = "128"
	// _maxCacheMiB bounds SZ_ANALYTIC_CACHE_SIZE: 1 TiB.
	_maxCacheMiB = 1 << 20
)

// newCache the cache of what is read of the events, of the size of
// SZ_ANALYTIC_CACHE_SIZE in MiB: nil, no cache, when 0.
func newCache(conf *settingpb.Config) (*partcache.Cache, error) {
	key := settingpb.Sz_SZ_ANALYTIC_CACHE_SIZE
	size := conf.GetDefault(key, _cacheMiB)

	mib, err := strconv.ParseInt(size, 10, 64)
	if err != nil || mib < 0 || mib > _maxCacheMiB {
		return nil, fmt.Errorf("%s: %q is not a number of MiB from 0 to %d",
			key, size, _maxCacheMiB)
	}

	return partcache.New(mib * _mib), nil
}

// newRecaps what the service makes the recaps of the tenants with.
func newRecaps(ctx context.Context,
	p dbx.Platform) (*analyticsvc.Recaps, error) {
	recaps, err := recapsrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("recaps repo: %w", err)
	}

	tenants, err := tenantrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("tenant repo: %w", err)
	}

	resources, err := resourcerepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("resource repo: %w", err)
	}

	return analyticsvc.NewRecaps(recaps, tenants, resources), nil
}

// NewDefaultHandler initializes the Analytic handler with its dependencies.
func NewDefaultHandler(ctx context.Context,
	appConf *settingpb.Config,
) (pb.AnalyticServiceServer, error) {
	// who sees the events of a resource follows the tenant memberships
	az, err := platformfac.NewAuthorizer(ctx, appConf)
	if err != nil {
		return nil, err
	}

	service, err := NewDefaultService(ctx, appConf, az)
	if err != nil {
		return nil, err
	}

	return analytichdl.New(service, az), nil
}
