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

package analyticsvc

import (
	"context"

	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ pb.AnalyticServiceServer = (*AnalyticService)(nil)

type AnalyticService struct {
	config     *settingpb.Config
	activities analyticrepos.IActivity
	dashboards analyticrepos.IDashboard
	events     *analyticrepos.Events
	authz      *authz.Authorizer
	// charts the turns of the charts, and of the visitors, computed at once.
	charts *turns
	// tops those of the top values, apart: they scan the events, and would
	// hold back the charts.
	tops *turns
	// reads those of the histograms and the latencies.
	reads *turns
	// cache what was read of the events, but for the recaps: none when nil.
	cache  *partcache.Cache
	recaps *Recaps
}

// New returns the service. The caller reaches the dashboards of the
// resources az gives it; the events are scoped by the handler, and what is
// read of them kept in cache, which may be nil.
func New(config *settingpb.Config,
	activities analyticrepos.IActivity,
	dashboards analyticrepos.IDashboard,
	events *analyticrepos.Events,
	az *authz.Authorizer,
	recaps *Recaps,
	cache *partcache.Cache,
) *AnalyticService {

	return &AnalyticService{
		config:     config,
		activities: activities,
		dashboards: dashboards,
		events:     events,
		authz:      az,
		charts:     newTurns(_maxCharts, _chartTimeout),
		tops:       newTurns(_maxTops, _topTimeout),
		reads:      newTurns(_maxReads, _readTimeout),
		cache:      cache,
		recaps:     recaps,
	}
}

func (srv *AnalyticService) Status(ctx context.Context,
	req *pb.StatusRequest) (*pb.StatusResponse, error) {

	_ = ctx
	_ = req

	return &pb.StatusResponse{Msg: "OK"}, nil
}

func (srv *AnalyticService) ListActivities(ctx context.Context,
	req *pb.ListActivitiesRequest) (*pb.ListActivitiesResponse, error) {

	return srv.activities.List(ctx, req)
}
