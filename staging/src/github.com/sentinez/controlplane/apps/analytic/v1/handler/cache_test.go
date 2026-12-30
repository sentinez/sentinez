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

package analytichdl

import (
	"context"
	"strings"
	"testing"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	analyticsvc "github.com/sentinez/controlplane/apps/analytic/v1/service"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// ownTenants an Authorizer whose user user_x is the member of tnt_x alone,
// of the resource rsrc_x.
func ownTenants(t *testing.T) *authz.Authorizer {
	t.Helper()

	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListMemberRequest,
		) (*platformpb.ListMemberResponse, error) {
			id := strings.TrimPrefix(req.GetUserId(), "user_")

			return &platformpb.ListMemberResponse{
				Members: []*platformpb.Member{{
					TenantId: "tnt_" + id,
					Roles:    []typepb.Role{typepb.Role_ROLE_ASSOCIATE},
				}},
			}, nil
		})
	resources := resourcemock.NewMockIResource(t)
	resources.EXPECT().List(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *platformpb.ListResourceRequest,
		) (*platformpb.ListResourceResponse, error) {
			id := strings.TrimPrefix(req.GetTenantIds()[0], "tnt_")

			return &platformpb.ListResourceResponse{
				Resources: []*platformpb.Resource{{Id: "rsrc_" + id}},
			}, nil
		})

	return authz.New(members, resources)
}

// anEvent an event per resource asked, in the first bucket.
type anEvent struct{ analyticrepos.IngressReader }

func (anEvent) Histogram(_ context.Context, filter *histogram.Filter,
	_ *eventfilter.Filter) ([]*histogram.Point, error) {
	var points []*histogram.Point
	for _, id := range filter.ResourceIds {
		points = append(points, &histogram.Point{
			Time: filter.From, ResourceId: id, Total: 1})
	}

	return points, nil
}

// TestKeptReadsStayInTheirTenant: the same request of another tenant is not
// answered with what was read for the first one.
func TestKeptReadsStayInTheirTenant(t *testing.T) {
	az := ownTenants(t)
	hdl := New(analyticsvc.New(nil, nil, nil,
		&analyticrepos.Events{HttpIngress: anEvent{}}, az, nil,
		partcache.New(1<<20)), az)

	for _, name := range []string{"a", "b", "a"} {
		resp, err := hdl.GetEventHistogram(
			authz.WithMethod(headerstest.User(t.Context(), "user_"+name),
				pb.GetAnalyticServiceGetEventHistogram()),
			&pb.GetEventHistogramRequest{
				Kind: pb.EventKind_EVENT_KIND_HTTP_INGRESS})

		require.NoError(t, err)
		require.NotEmpty(t, resp.GetPoints())
		for _, point := range resp.GetPoints() {
			assert.Equal(t, "rsrc_"+name, point.GetResourceId())
		}
	}
}
